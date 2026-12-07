package github

import (
	"context"
	"fmt"
	"sort"
)

type ConversationComment struct {
	ID           int64  `json:"id"`
	User         User   `json:"user"`
	Body         string `json:"body"`
	HTMLURL      string `json:"html_url"`
	CreatedAt    string `json:"created_at"`
	SubmittedAt  string `json:"submitted_at,omitempty"`
	Path         string `json:"path,omitempty"`
	Line         *int   `json:"line,omitempty"`
	OriginalLine *int   `json:"original_line,omitempty"`
	InReplyToID  int64  `json:"in_reply_to_id,omitempty"`
	State        string `json:"state,omitempty"`
}

type ConversationThread struct {
	Kind     string                `json:"kind"`
	Comments []ConversationComment `json:"comments"`
}

func (c *Client) conversationPages(ctx context.Context, path string) ([]ConversationComment, error) {
	all := []ConversationComment{}
	for page := 1; ; page++ {
		var batch []ConversationComment
		if err := c.decode(ctx, fmt.Sprintf("%s?per_page=100&page=%d", path, page), &batch); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < 100 {
			return all, nil
		}
	}
}

func (c *Client) GetConversation(ctx context.Context, owner, repo string, number int) ([]ConversationThread, error) {
	base := fmt.Sprintf("/repos/%s/%s", owner, repo)
	threads := []ConversationThread{}
	for _, source := range []struct{ kind, path string }{
		{"comment", fmt.Sprintf("%s/issues/%d/comments", base, number)},
		{"review", fmt.Sprintf("%s/pulls/%d/reviews", base, number)},
		{"file", fmt.Sprintf("%s/pulls/%d/comments", base, number)},
	} {
		comments, err := c.conversationPages(ctx, source.path)
		if err != nil {
			return nil, err
		}
		byID := map[int64]int{}
		sort.SliceStable(comments, func(i, j int) bool { return comments[i].CreatedAt < comments[j].CreatedAt })
		for _, comment := range comments {
			if source.kind == "review" {
				if comment.State == "PENDING" || comment.Body == "" {
					continue
				}
				comment.CreatedAt = comment.SubmittedAt
			}
			if comment.InReplyToID != 0 {
				if index, ok := byID[comment.InReplyToID]; ok {
					threads[index].Comments = append(threads[index].Comments, comment)
					byID[comment.ID] = index
					continue
				}
			}
			byID[comment.ID] = len(threads)
			threads = append(threads, ConversationThread{Kind: source.kind, Comments: []ConversationComment{comment}})
		}
	}
	sort.SliceStable(threads, func(i, j int) bool { return threads[i].Comments[0].CreatedAt < threads[j].Comments[0].CreatedAt })
	return threads, nil
}
