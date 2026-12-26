// Package setup implements `anyplug space init`.
package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"anyplug/internal/anclient"
	"anyplug/internal/config"
	"anyplug/internal/manager"
	"anyplug/internal/publish"
)

// NewInitCmd returns the "anyplug space init" command.
func NewInitCmd() *cobra.Command {
	var (
		spaceID string
		name    string
	)
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create or complete the AnyPlug space in Anytype",
		Long: "Ensures the AnyPlug space exists with the plugin type, its properties,\n" +
			"the Plugins query, the sidebar widget and the AnyPlug page, then records\n" +
			"the ids in config.json. Reuses --space or the configured space; otherwise\n" +
			"finds a space named --name or creates it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd.Context(), spaceID, name, cmd.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&spaceID, "space", "", "existing space id to reuse")
	cmd.Flags().StringVar(&name, "name", "AnyPlug", "space name to find or create")
	return cmd
}

func run(parent context.Context, spaceID, name string, out io.Writer) error {
	if parent == nil {
		parent = context.Background()
	}
	cfg, err := manager.Active.Config()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	key, err := cfg.Key()
	if err != nil {
		return fmt.Errorf("api key: %w", err)
	}
	if key == "" {
		return errors.New("no API key: configure key_file or api_key first")
	}
	api := anclient.New(cfg.APIURL, key, "")
	if cfg.Publish == nil {
		cfg.Publish = &config.Publish{}
	}
	pub := cfg.Publish

	switch {
	case spaceID != "":
		pub.SpaceID = spaceID
	case pub.SpaceID != "":
		// Reuse the configured space.
	default:
		spaces, err := api.ListSpaces(parent)
		if err != nil {
			return fmt.Errorf("list spaces: %w", err)
		}
		for _, s := range spaces {
			if strings.EqualFold(s.Name, name) {
				pub.SpaceID = s.ID
				break
			}
		}
		if pub.SpaceID == "" {
			id, err := api.CreateSpace(parent, name, "Plugin dashboard published by anyplug — mirror of plugin state plus run-now/enabled controls.")
			if err != nil {
				return fmt.Errorf("create space: %w", err)
			}
			pub.SpaceID = id
		}
	}
	api.SpaceID = pub.SpaceID
	if pub.TypeKey == "" {
		pub.TypeKey = publish.TypeKey
	}

	createdProps := 0
	for _, p := range publish.Schema {
		has, err := api.HasProperty(parent, p.Key)
		if err != nil {
			return fmt.Errorf("properties: %w", err)
		}
		if has {
			continue
		}
		if err := api.CreateProperty(parent, p); err != nil {
			return fmt.Errorf("create property %s: %w", p.Key, err)
		}
		createdProps++
	}

	hasType, err := api.HasType(parent, pub.TypeKey)
	if err != nil {
		return fmt.Errorf("type: %w", err)
	}
	typeCreated := false
	fieldsAdded := 0
	if !hasType {
		keys := make([]string, 0, len(publish.Schema)+1)
		for _, p := range publish.Schema {
			keys = append(keys, p.Key)
		}
		keys = append(keys, publish.PropDescription)
		if err := api.CreateType(parent, "Plugin", pub.TypeKey, "Plugins", keys); err != nil {
			return fmt.Errorf("create type: %w", err)
		}
		typeCreated = true
	} else {
		// Existing spaces may predate newer schema fields: add what is missing.
		existing, err := api.TypePropertyKeys(parent, pub.TypeKey)
		if err != nil {
			return fmt.Errorf("type fields: %w", err)
		}
		have := make(map[string]bool, len(existing))
		for _, k := range existing {
			have[k] = true
		}
		var missing []string
		for _, p := range publish.Schema {
			if !have[p.Key] {
				missing = append(missing, p.Key)
			}
		}
		if !have[publish.PropDescription] {
			missing = append(missing, publish.PropDescription)
		}
		if len(missing) > 0 {
			if err := api.AddTypeProperties(parent, pub.TypeKey, missing); err != nil {
				return fmt.Errorf("add type properties: %w", err)
			}
			fieldsAdded = len(missing)
		}
	}

	if pub.QueryID == "" {
		q, err := api.CreateQuery(parent, "Plugins", pub.TypeKey)
		if err != nil {
			return fmt.Errorf("create query: %w", err)
		}
		pub.QueryID, pub.ViewID = q.ID, q.ViewID
	}
	if pub.PageID == "" {
		id, err := api.Create(parent, anclient.NewObject{Type: "page", Name: name, Markdown: publish.Doc})
		if err != nil {
			return fmt.Errorf("create page: %w", err)
		}
		pub.PageID = id
	}
	if pub.WidgetID == "" {
		id, err := api.CreateWidget(parent, pub.QueryID, pub.ViewID)
		if err != nil {
			return fmt.Errorf("create widget: %w", err)
		}
		pub.WidgetID = id
	}

	if err := config.Save(manager.Active.ConfigPath, cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	fmt.Fprintf(out, "AnyPlug space %s ready\n", pub.SpaceID)
	fmt.Fprintf(out, "  properties created: %d, type created: %v, type fields added: %d\n", createdProps, typeCreated, fieldsAdded)
	fmt.Fprintf(out, "  query %s (view %s)\n  page %s\n  widget %s\n", pub.QueryID, pub.ViewID, pub.PageID, pub.WidgetID)
	fmt.Fprintf(out, "  saved to %s\n", manager.Active.ConfigPath)
	return nil
}
