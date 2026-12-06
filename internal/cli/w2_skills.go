package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
)

// SkillsSnapshotReport is the JSON output of `gbot-go admin skills publish-snapshot`.
type SkillsSnapshotReport struct {
	Published   bool   `json:"published"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// SkillsCacheReport is the JSON output of `gbot-go admin skills invalidate-cache`.
type SkillsCacheReport struct {
	Invalidated bool `json:"invalidated"`
}

func runAdminSkillsUpdate(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin skills update", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	botFlag := fs.String("bot", "", "Bot name or agent ID")
	nameFlag := fs.String("name", "", "Skill name")
	descFlag := fs.String("description", "", "Optional skill description")
	contentFlag := fs.String("content", "", "Skill content (markdown/text)")
	contentFile := fs.String("content-file", "", "Read skill content from a local file")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go admin skills update [--bot <name>] --name <skill> [--description <text>] (--content <text> | --content-file <path>) [--json] <bot>"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	botTarget, ok, err := resolveSingleBotArg(*botFlag, pos)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	if !ok {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	skillName := strings.TrimSpace(*nameFlag)
	if skillName == "" {
		fmt.Fprintln(opts.stderr(), "error: skill name is required (--name)")
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	content := *contentFlag
	if *contentFile != "" {
		if content != "" {
			fmt.Fprintln(opts.stderr(), "error: specify only one of --content or --content-file")
			return 2
		}
		raw, err := os.ReadFile(*contentFile)
		if err != nil {
			fmt.Fprintf(opts.stderr(), "error reading skill file %s: %v\n", *contentFile, err)
			return 1
		}
		content = string(raw)
	}
	if strings.TrimSpace(content) == "" {
		fmt.Fprintln(opts.stderr(), "error: skill content is required (--content <text> or --content-file <path>)")
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	agent, err := client.ResolveAgent(ctx, botTarget)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	res, err := client.UpdateAgentSkill(ctx, agent.AgentID, skillName, *descFlag, content)
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), res)
		return 0
	}
	if res.Skill != nil {
		fmt.Fprintf(opts.stdout(), "updated skill %s (%s)\n", nonEmptyOrDash(res.Skill.Name), nonEmptyOrDash(res.Skill.SourcePath))
	} else {
		fmt.Fprintf(opts.stdout(), "updated skill %s (plugins=%d)\n", skillName, len(res.Plugins))
	}
	return 0
}

func runAdminSkillsPublishSnapshot(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin skills publish-snapshot", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	fingerprintFlag := fs.String("fingerprint", "", "Skills snapshot fingerprint (hex)")
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go admin skills publish-snapshot --fingerprint <hex> [--json]"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}
	fingerprint := strings.TrimSpace(*fingerprintFlag)
	if fingerprint == "" {
		fmt.Fprintln(opts.stderr(), "error: fingerprint is required (--fingerprint)")
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if err := client.PublishUserSkillsSnapshot(ctx, fingerprint); err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), SkillsSnapshotReport{Published: true, Fingerprint: fingerprint})
		return 0
	}
	fmt.Fprintln(opts.stdout(), "published skills snapshot")
	return 0
}

func runAdminSkillsInvalidateCache(ctx context.Context, args []string, opts Options) int {
	fs := flag.NewFlagSet("admin skills invalidate-cache", flag.ContinueOnError)
	fs.SetOutput(opts.stderr())
	jsonOut := fs.Bool("json", false, "Output JSON")
	usage := "usage: gbot-go admin skills invalidate-cache [--json]"
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) > 0 {
		fmt.Fprintln(opts.stderr(), usage)
		return 2
	}

	client, err := opts.client()
	if err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if err := client.InvalidateUserSkillsCache(ctx); err != nil {
		fmt.Fprintf(opts.stderr(), "error: %v\n", err)
		return 1
	}
	if *jsonOut {
		writeJSON(opts.stdout(), SkillsCacheReport{Invalidated: true})
		return 0
	}
	fmt.Fprintln(opts.stdout(), "invalidated user skills cache")
	return 0
}
