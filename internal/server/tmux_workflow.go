package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type tmuxWorkflowStep struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type tmuxWorkflowState struct {
	ID     string               `json:"id"`
	Status string               `json:"status"`
	Steps  []tmuxWorkflowStep   `json:"steps"`
	Output string               `json:"output"`
	Error  string               `json:"error,omitempty"`
	Result *tmuxSessionResponse `json:"result,omitempty"`
}

type tmuxWorkflow struct {
	mu      sync.Mutex
	state   tmuxWorkflowState
	changed chan struct{}
}

func (flow *tmuxWorkflow) snapshot() tmuxWorkflowState {
	flow.mu.Lock()
	defer flow.mu.Unlock()
	state := flow.state
	state.Steps = append([]tmuxWorkflowStep{}, state.Steps...)
	return state
}

func (flow *tmuxWorkflow) update(apply func(*tmuxWorkflowState)) {
	flow.mu.Lock()
	defer flow.mu.Unlock()
	apply(&flow.state)
	close(flow.changed)
	flow.changed = make(chan struct{})
}

func (flow *tmuxWorkflow) stage(name string) {
	flow.update(func(state *tmuxWorkflowState) {
		for i := range state.Steps {
			step := &state.Steps[i]
			if step.Status == "running" {
				step.Status = "done"
			}
			if step.Name == name {
				step.Status = "running"
			}
		}
	})
}

func (flow *tmuxWorkflow) output(text string) {
	flow.update(func(state *tmuxWorkflowState) {
		state.Output += text
		if len(state.Output) > 32000 {
			state.Output = state.Output[len(state.Output)-32000:]
		}
	})
}

func tmuxWorkflowKey(owner, repo string, number int) string {
	return fmt.Sprintf("%s/%s#%d", owner, repo, number)
}

func (s *Server) startTmuxWorkflow(owner, repo string, number int, picks []tmuxPick, attach string) *tmuxWorkflow {
	key := tmuxWorkflowKey(owner, repo, number)
	s.workflowMu.Lock()
	defer s.workflowMu.Unlock()
	if flow := s.workflows[key]; flow != nil && flow.snapshot().Status == "running" {
		return flow
	}
	flow := &tmuxWorkflow{
		changed: make(chan struct{}),
		state: tmuxWorkflowState{
			ID:     fmt.Sprint(time.Now().UnixNano()),
			Status: "running",
			Steps:  []tmuxWorkflowStep{{"fetch", "pending"}, {"checkout", "pending"}, {"setup", "pending"}, {"tmux", "pending"}},
		},
	}
	s.workflows[key] = flow
	close(s.workflowChanged)
	s.workflowChanged = make(chan struct{})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		result, err := s.createTmuxSession(ctx, owner, repo, number, picks, s.cfg.Tmux.Prepare[owner+"/"+repo], flow)
		flow.update(func(state *tmuxWorkflowState) {
			state.Status = "ready"
			if err != nil {
				state.Status = "error"
				state.Error = err.Error()
			} else {
				result.Attach = attach
				state.Result = result
			}
			for i := range state.Steps {
				if state.Steps[i].Status == "running" {
					state.Steps[i].Status = "done"
					if err != nil {
						state.Steps[i].Status = "error"
					}
				}
			}
		})
	}()
	return flow
}

func (s *Server) tmuxWorkflowRunning(owner, repo string, number int) bool {
	s.workflowMu.Lock()
	defer s.workflowMu.Unlock()
	flow := s.workflows[tmuxWorkflowKey(owner, repo, number)]
	return flow != nil && flow.snapshot().Status == "running"
}

func (s *Server) clearTmuxWorkflow(owner, repo string, number int) bool {
	s.workflowMu.Lock()
	defer s.workflowMu.Unlock()
	key := tmuxWorkflowKey(owner, repo, number)
	if flow := s.workflows[key]; flow != nil {
		if flow.snapshot().Status == "running" {
			return false
		}
		delete(s.workflows, key)
		close(s.workflowChanged)
		s.workflowChanged = make(chan struct{})
	}
	return true
}

func (s *Server) handleTmuxWorkflowStream(w http.ResponseWriter, r *http.Request) {
	owner, repo, number, ok := prPath(w, r)
	if !ok {
		return
	}
	streamHeaders(w)
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	ticker := time.NewTicker(streamPingInterval)
	defer ticker.Stop()
	var changed <-chan struct{}
	for {
		s.workflowMu.Lock()
		flow := s.workflows[tmuxWorkflowKey(owner, repo, number)]
		started := s.workflowChanged
		s.workflowMu.Unlock()
		changed = nil
		if flow != nil {
			flow.mu.Lock()
			changed = flow.changed
			flow.mu.Unlock()
		}
		var state any
		if flow != nil {
			state = flow.snapshot()
		}
		if err := writeEvent(w, rc, "workflow", state); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-started:
		case <-ticker.C:
		}
	}
}
