package xportal

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os"
	"strings"

	"golang.org/x/mod/modfile"
)

// inheritPortalReplacements returns the replaces declared in Portal's go.mod.
// Go only honors main-module replaces, and xportal builds Portal as a dependency.
func (env environment) inheritPortalReplacements(ctx context.Context) []Replace {
	version := env.portalVersion
	if version == "" {
		version = "latest"
	}
	mod := env.portalModulePath + "@" + version

	// runCommand takes its timeout only from ctx.Deadline(), and timeoutGoGet is
	// applied to the later go get; bound this first network call likewise.
	if env.timeoutGoGet > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, env.timeoutGoGet)
		defer cancel()
	}

	cmd := env.newGoModCommand(ctx, "download", "-json", mod)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	if err := env.runCommand(ctx, cmd); err != nil {
		log.Printf("[WARN] could not download %s; skipping inherited replacements: %v", mod, err)
		return nil
	}

	var info struct {
		Path    string `json:"Path"`
		Version string `json:"Version"`
		GoMod   string `json:"GoMod"`
		Error   string `json:"Error"`
	}
	if err := json.Unmarshal(buf.Bytes(), &info); err != nil {
		log.Printf("[WARN] could not parse go mod download output for %s; skipping inherited replacements: %v", mod, err)
		return nil
	}
	if info.Error != "" {
		log.Printf("[WARN] go mod download reported an error for %s; skipping inherited replacements: %s", mod, info.Error)
		return nil
	}
	if info.GoMod == "" {
		log.Printf("[WARN] go mod download output for %s has no go.mod path; skipping inherited replacements", mod)
		return nil
	}

	data, err := os.ReadFile(info.GoMod)
	if err != nil {
		log.Printf("[WARN] could not read %s; skipping inherited replacements: %v", info.GoMod, err)
		return nil
	}

	name := info.Path
	if info.Version != "" {
		name += "@" + info.Version
	}
	replacements, err := parseGoModReplacements(data, name)
	if err != nil {
		log.Printf("[WARN] could not parse %s go.mod; skipping inherited replacements: %v", mod, err)
		return nil
	}

	for _, r := range replacements {
		log.Printf("[INFO] Inherited replace %s => %s (from Portal go.mod)", r.Old.String(), r.New.String())
	}
	return replacements
}

// parseGoModReplacements skips replacements with no version on the new side:
// local paths cannot resolve from a generated module, and unpinned module
// replaces float to the latest version instead of a fixed one.
func parseGoModReplacements(data []byte, filename string) ([]Replace, error) {
	// Parse strictly: ParseLax drops replace directives from dependency
	// go.mods, which is exactly what this function needs to read.
	f, err := modfile.Parse(filename, data, nil)
	if err != nil {
		return nil, err
	}

	var replacements []Replace
	for _, rm := range f.Replace {
		if rm.Old.Path == "" || rm.New.Path == "" {
			continue
		}
		if rm.New.Version == "" {
			continue
		}

		oldPath := rm.Old.Path
		if rm.Old.Version != "" {
			oldPath += "@" + rm.Old.Version
		}
		newPath := rm.New.Path + "@" + rm.New.Version
		replacements = append(replacements, NewReplace(oldPath, newPath))
	}
	return replacements, nil
}

// dropOverridden drops inherited replacements an explicit one already covers:
// identical old specs, or any version when the explicit side is versionless.
// Directives for other versions are kept so Go composes them per version.
func dropOverridden(inherited, explicit []Replace) []Replace {
	exact := make(map[string]bool, len(explicit))
	bare := make(map[string]bool)
	for _, r := range explicit {
		old := string(r.Old)
		exact[old] = true
		if path, version, _ := strings.Cut(old, "@"); version == "" {
			bare[path] = true
		}
	}

	var kept []Replace
	for _, r := range inherited {
		old := string(r.Old)
		path, _, _ := strings.Cut(old, "@")
		if exact[old] || bare[path] {
			continue
		}
		kept = append(kept, r)
	}
	return kept
}
