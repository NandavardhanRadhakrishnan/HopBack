package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/store"
)

func (a *App) feedbackCmd() *cobra.Command {
	fb := &cobra.Command{Use: "feedback", Short: "Record the developer's bugs, requests and questions"}
	fb.AddCommand(a.feedbackAddCmd(), a.feedbackUpdateCmd(), a.feedbackListCmd())
	return fb
}

func (a *App) feedbackAddCmd() *cobra.Command {
	var typ, text, about, status, answer, note string
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Record feedback from the developer, in their words",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.write(func() ([]store.Op, error) {
				return []store.Op{store.FeedbackAdd{Type: model.FeedbackType(typ), Text: text, About: splitList(about),
					Status: model.FeedbackStatus(status), Answer: answer, Note: note}}, nil
			}, firstCreated)
		},
	}
	f := cmd.Flags()
	f.StringVar(&typ, "type", "", "bug|request|question")
	f.StringVar(&text, "text", "", "the developer's words, verbatim")
	f.StringVar(&about, "about", "", "comma-separated task IDs it is about")
	f.StringVar(&status, "status", "", "raised|answered|accepted|dismissed (default raised)")
	f.StringVar(&answer, "answer", "", "the answer, for a question already answered")
	f.StringVar(&note, "note", "", "how it was handled, or why it was dismissed")
	cmd.MarkFlagRequired("type")
	cmd.MarkFlagRequired("text")
	return cmd
}

func (a *App) feedbackUpdateCmd() *cobra.Command {
	var typ, text, about, status, answer, note, conv string
	cmd := &cobra.Command{
		Use:   "update F-n",
		Short: "Change feedback: answer it, accept, dismiss, or link what it became",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.write(func() ([]store.Op, error) {
				op := store.FeedbackUpdate{ID: args[0], ConvertedTo: splitList(conv)}
				f := cmd.Flags()
				if f.Changed("type") {
					v := model.FeedbackType(typ)
					op.Type = &v
				}
				if f.Changed("text") {
					op.Text = &text
				}
				if f.Changed("about") {
					v := splitList(about)
					op.About = &v
				}
				if f.Changed("status") {
					v := model.FeedbackStatus(status)
					op.Status = &v
				}
				if f.Changed("answer") {
					op.Answer = &answer
				}
				if f.Changed("note") {
					op.Note = &note
				}
				return []store.Op{op}, nil
			}, ok)
		},
	}
	f := cmd.Flags()
	f.StringVar(&typ, "type", "", "bug|request|question")
	f.StringVar(&text, "text", "", "corrected words")
	f.StringVar(&about, "about", "", "comma-separated task IDs (empty clears)")
	f.StringVar(&status, "status", "", "raised|answered|accepted|converted|dismissed")
	f.StringVar(&answer, "answer", "", "the answer to a question")
	f.StringVar(&note, "note", "", "how it was handled, or why it was dismissed")
	f.StringVar(&conv, "converted-to", "", "comma-separated T-n/D-n it became (added to existing links; marks it converted)")
	return cmd
}

func (a *App) feedbackListCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List open feedback (raised), or all of it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			pc, err := a.open("")
			if err != nil {
				return err
			}
			snap, err := pc.Store.Load()
			if err != nil {
				return err
			}
			items := []model.Feedback{}
			for _, f := range snap.Feedback.Items {
				if all || f.IsOpen() {
					items = append(items, f)
				}
			}
			if a.jsonOut {
				return a.printJSON(items)
			}
			for _, f := range items {
				line := fmt.Sprintf("%-6s%-11s%-10s%s", f.ID, f.Status, f.Type, f.Text)
				if len(f.About) > 0 {
					line += " (about " + strings.Join(f.About, ", ") + ")"
				}
				if len(f.ConvertedTo) > 0 {
					line += " -> " + strings.Join(f.ConvertedTo, ", ")
				}
				fmt.Fprintln(a.Out, line)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "include answered, accepted, converted and dismissed feedback")
	return cmd
}
