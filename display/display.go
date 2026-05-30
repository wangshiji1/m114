package display

import (
	"fmt"
	"os"
	"strings"

	"gitmgr/gitops"

	"github.com/olekukonko/tablewriter"
	tw "github.com/olekukonko/tablewriter/tw"
)

func StatusTable(statuses []gitops.RepoStatus) {
	table := tablewriter.NewTable(os.Stdout,
		tablewriter.WithHeader([]string{"Repo", "Branch", "Ahead", "Behind", "Staged", "Unstaged", "Untracked", "Modified", "Stash", "Status"}),
		tablewriter.WithHeaderAlignment(tw.AlignLeft),
		tablewriter.WithRowAlignment(tw.AlignLeft),
		tablewriter.WithBorders(tw.Border{Left: tw.Off, Right: tw.Off, Top: tw.Off, Bottom: tw.Off}),
		tablewriter.WithHeaderAutoFormat(tw.Off),
		tablewriter.WithRowAutoWrap(0),
		tablewriter.WithPadding(tw.Padding{Left: " ", Right: " "}),
	)

	for _, s := range statuses {
		status := "clean"
		if s.Error != "" {
			status = "ERR " + s.Error
		} else if !s.Clean {
			status = "dirty"
		}
		row := []string{
			s.Name,
			s.Branch,
			fmt.Sprintf("%d", s.Ahead),
			fmt.Sprintf("%d", s.Behind),
			fmt.Sprintf("%d", s.Staged),
			fmt.Sprintf("%d", s.Unstaged),
			fmt.Sprintf("%d", s.Untracked),
			fmt.Sprintf("%d", s.Modified),
			fmt.Sprintf("%d", s.StashCount),
			status,
		}
		table.Append(row)
	}
	table.Render()
}

func Summary(statuses []gitops.RepoStatus) {
	total := len(statuses)
	clean := 0
	dirty := 0
	errors := 0
	totalModified := 0
	totalStaged := 0
	totalUntracked := 0
	branchMap := map[string]int{}

	for _, s := range statuses {
		if s.Error != "" {
			errors++
			continue
		}
		if s.Clean {
			clean++
		} else {
			dirty++
		}
		totalModified += s.Modified
		totalStaged += s.Staged
		totalUntracked += s.Untracked
		branchMap[s.Branch]++
	}

	fmt.Println()
	fmt.Printf("  Total: %d  |  Clean: %d  |  Dirty: %d  |  Errors: %d\n", total, clean, dirty, errors)
	fmt.Printf("  Staged: %d  |  Modified: %d  |  Untracked: %d\n", totalStaged, totalModified, totalUntracked)
	fmt.Print("  Branches: ")
	branches := make([]string, 0, len(branchMap))
	for b, c := range branchMap {
		branches = append(branches, fmt.Sprintf("%s(%d)", b, c))
	}
	fmt.Println(strings.Join(branches, ", "))
	fmt.Println()
}

func OpResult(name string, op string, output string, err error) {
	icon := "OK"
	msg := ""
	if err != nil {
		icon = "FAIL"
		msg = err.Error()
		fmt.Printf("  [%s] %s %s -- %s\n", icon, name, op, msg)
	} else {
		fmt.Printf("  [%s] %s %s\n", icon, name, op)
		if output != "" {
			for _, line := range strings.Split(output, "\n") {
				fmt.Printf("      %s\n", line)
			}
		}
	}
}
