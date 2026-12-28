package content

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStoreConfigDefaultsAndPriority(t *testing.T) {
	store, root := setupStore(t)

	cfg, err := store.Config()
	if err != nil {
		t.Fatalf("Config with no files error: %v", err)
	}
	if !reflect.DeepEqual(cfg, DefaultConfig()) {
		t.Fatalf("Config with no files = %+v, want defaults", cfg)
	}

	writeTestFile(t, filepath.Join(root, ConfigFileYML), "hide-items: true\n")
	cfg, err = store.Config()
	if err != nil {
		t.Fatalf("Config yml error: %v", err)
	}
	if !cfg.HideItems {
		t.Fatal("Config yml HideItems = false, want true")
	}

	writeTestFile(t, filepath.Join(root, ConfigFileYAML), "hide-items: false\n")
	cfg, err = store.Config()
	if err != nil {
		t.Fatalf("Config yaml error: %v", err)
	}
	if cfg.HideItems {
		t.Fatal("Config yaml should override yml, HideItems = true")
	}

	writeTestFile(t, filepath.Join(root, ConfigFileJSON), `{"hide-items": true}`)
	cfg, err = store.Config()
	if err != nil {
		t.Fatalf("Config json error: %v", err)
	}
	if !cfg.HideItems {
		t.Fatal("Config json should override yaml, HideItems = false")
	}
}

func TestStoreConfigReadErrors(t *testing.T) {
	t.Run("config path is directory", func(t *testing.T) {
		store, root := setupStore(t)
		if err := os.Mkdir(filepath.Join(root, ConfigFileJSON), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(root, ConfigFileYAML), "hide-items: true\n")

		cfg, err := store.Config()
		if err == nil || !strings.Contains(err.Error(), "read config.json") {
			t.Fatalf("Config error = %v, want read config.json error", err)
		}
		if !reflect.DeepEqual(cfg, DefaultConfig()) {
			t.Fatalf("Config = %+v, want defaults", cfg)
		}
	})

	t.Run("stat permission error", func(t *testing.T) {
		store, root := setupStore(t)
		if err := os.Chmod(root, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(root, 0o755) })

		cfg, err := store.Config()
		if err == nil || !strings.Contains(err.Error(), "stat config.json") {
			t.Fatalf("Config error = %v, want stat config.json error", err)
		}
		if !reflect.DeepEqual(cfg, DefaultConfig()) {
			t.Fatalf("Config = %+v, want defaults", cfg)
		}
		if err := os.Chmod(root, 0o755); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStoreConfigParseErrors(t *testing.T) {
	cases := []struct {
		name string
		file string
		data string
	}{
		{"json syntax", ConfigFileJSON, `{"hide-items":`},
		{"json unknown camel case", ConfigFileJSON, `{"hideItems": true}`},
		{"json unknown capitalized case", ConfigFileJSON, `{"Hide-Items": true}`},
		{"json unknown upper case", ConfigFileJSON, `{"HIDE-ITEMS": true}`},
		{"json unknown snake case", ConfigFileJSON, `{"hide_items": true}`},
		{"json unknown show hidden", ConfigFileJSON, `{"show-hidden-resources": false}`},
		{"json wrong type", ConfigFileJSON, `{"hide-items": "yes"}`},
		{"json multiple values", ConfigFileJSON, `{"hide-items": true} {"hide-items": false}`},
		{"json trailing garbage", ConfigFileJSON, `{"hide-items": true} nope`},
		{"yaml unknown camel case", ConfigFileYAML, "hideItems: true\n"},
		{"yaml unknown snake case", ConfigFileYAML, "hide_items: true\n"},
		{"yaml unknown show hidden", ConfigFileYAML, "show-hidden-resources: false\n"},
		{"yaml wrong type int", ConfigFileYAML, "hide-items: 2\n"},
		{"yaml duplicate key", ConfigFileYAML, "hide-items: true\nhide-items: false\n"},
		{"yaml syntax", ConfigFileYAML, "hide-items: [\n"},
		{"yaml multiple documents", ConfigFileYAML, "hide-items: true\n---\nhide-items: false\n"},
		{"yaml second document error", ConfigFileYML, "hide-items: true\n---\n[\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, root := setupStore(t)
			writeTestFile(t, filepath.Join(root, tc.file), tc.data)

			cfg, err := store.Config()
			if err == nil {
				t.Fatalf("Config(%s) expected error", tc.name)
			}
			if !strings.Contains(err.Error(), "parse "+tc.file) {
				t.Fatalf("Config(%s) error = %v, want parse %s", tc.name, err, tc.file)
			}
			if !reflect.DeepEqual(cfg, DefaultConfig()) {
				t.Fatalf("Config(%s) = %+v, want defaults", tc.name, cfg)
			}
		})
	}
}

func TestStoreConfigContentExtensions(t *testing.T) {
	t.Run("json enabled", func(t *testing.T) {
		store, root := setupStore(t)
		writeTestFile(t, filepath.Join(root, ConfigFileJSON), `{"hide-items": true, "header": {"extend-content": true}, "footer": {"extend-content": true}}`)

		cfg, err := store.Config()
		if err != nil {
			t.Fatalf("Config error: %v", err)
		}
		want := Config{
			HideItems: true,
			Header:    ContentExtension{ExtendContent: true},
			Footer:    ContentExtension{ExtendContent: true},
		}
		if !reflect.DeepEqual(cfg, want) {
			t.Fatalf("Config = %+v, want %+v", cfg, want)
		}
	})

	t.Run("yaml enabled", func(t *testing.T) {
		store, root := setupStore(t)
		writeTestFile(t, filepath.Join(root, ConfigFileYAML), "header:\n  extend-content: true\nfooter:\n  extend-content: true\n")

		cfg, err := store.Config()
		if err != nil {
			t.Fatalf("Config error: %v", err)
		}
		want := Config{
			Header: ContentExtension{ExtendContent: true},
			Footer: ContentExtension{ExtendContent: true},
		}
		if !reflect.DeepEqual(cfg, want) {
			t.Fatalf("Config = %+v, want %+v", cfg, want)
		}
	})

	t.Run("nested empty objects default false", func(t *testing.T) {
		for _, tc := range []struct {
			file string
			data string
		}{
			{ConfigFileJSON, `{"header": {}, "footer": {}}`},
			{ConfigFileJSON, `{"header": null, "footer": null}`},
			{ConfigFileYAML, "header: {}\nfooter: {}\n"},
			{ConfigFileYAML, "header:\nfooter:\n"},
			{ConfigFileYML, "header:\n  extend-content: false\nfooter: {}\n"},
		} {
			store, root := setupStore(t)
			writeTestFile(t, filepath.Join(root, tc.file), tc.data)
			cfg, err := store.Config()
			if err != nil {
				t.Fatalf("Config(%s) error: %v", tc.file, err)
			}
			if !reflect.DeepEqual(cfg, DefaultConfig()) {
				t.Fatalf("Config(%s) = %+v, want defaults", tc.file, cfg)
			}
		}
	})
}

func TestStoreConfigContentExtensionErrors(t *testing.T) {
	cases := []struct {
		name string
		file string
		data string
	}{
		{"json header unknown key", ConfigFileJSON, `{"header": {"extendContent": true}}`},
		{"json footer unknown key", ConfigFileJSON, `{"footer": {"other": true}}`},
		{"json header wrong value type", ConfigFileJSON, `{"header": {"extend-content": "yes"}}`},
		{"json footer wrong value type", ConfigFileJSON, `{"footer": {"extend-content": 1}}`},
		{"json header not object", ConfigFileJSON, `{"header": true}`},
		{"json footer array", ConfigFileJSON, `{"footer": []}`},
		{"yaml header unknown key", ConfigFileYAML, "header:\n  extendContent: true\n"},
		{"yaml footer unknown key", ConfigFileYAML, "footer:\n  other: true\n"},
		{"yaml header wrong type", ConfigFileYAML, "header: true\n"},
		{"yaml footer wrong value type", ConfigFileYML, "footer:\n  extend-content: 2\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, root := setupStore(t)
			writeTestFile(t, filepath.Join(root, tc.file), tc.data)

			cfg, err := store.Config()
			if err == nil {
				t.Fatalf("Config(%s) expected error", tc.name)
			}
			if !strings.Contains(err.Error(), "parse "+tc.file) {
				t.Fatalf("Config(%s) error = %v, want parse %s", tc.name, err, tc.file)
			}
			if !reflect.DeepEqual(cfg, DefaultConfig()) {
				t.Fatalf("Config(%s) = %+v, want defaults", tc.name, cfg)
			}
		})
	}
}

func TestStoreConfigEmptyAndFalse(t *testing.T) {
	cases := []struct {
		name string
		file string
		data string
	}{
		{"empty json", ConfigFileJSON, ""},
		{"whitespace json", ConfigFileJSON, " \n\t"},
		{"empty yaml", ConfigFileYAML, ""},
		{"whitespace yml", ConfigFileYML, " \n"},
		{"json false", ConfigFileJSON, `{"hide-items": false}`},
		{"yaml false", ConfigFileYAML, "hide-items: false\n"},
		{"yml empty object", ConfigFileYML, "{}\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, root := setupStore(t)
			writeTestFile(t, filepath.Join(root, tc.file), tc.data)

			cfg, err := store.Config()
			if err != nil {
				t.Fatalf("Config(%s) error: %v", tc.name, err)
			}
			if !reflect.DeepEqual(cfg, DefaultConfig()) {
				t.Fatalf("Config(%s) = %+v, want defaults", tc.name, cfg)
			}
		})
	}
}

func TestParseConfigUnsupportedFormat(t *testing.T) {
	if _, err := parseConfig("config.toml", []byte("hide-items = true")); err == nil {
		t.Fatal("parseConfig unsupported expected error")
	}
}

func TestStoreChildrenSkipsRootConfigFiles(t *testing.T) {
	store, root := setupStore(t)
	writeTestFile(t, filepath.Join(root, ConfigFileJSON), `{}`)
	writeTestFile(t, filepath.Join(root, ConfigFileYAML), "{}")
	if err := os.Mkdir(filepath.Join(root, ConfigFileYML), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "plain.txt"), "plain")
	writeTestFile(t, filepath.Join(root, "sub", ConfigFileJSON), `{}`)

	rootChildren := store.Children(store.Resource(""))
	if len(rootChildren) != 2 {
		t.Fatalf("root children = %+v, want plain.txt and sub", rootChildren)
	}
	rootNames := map[string]bool{}
	for _, child := range rootChildren {
		rootNames[child.Name] = true
	}
	if !rootNames["plain.txt"] || !rootNames["sub"] {
		t.Fatalf("root children = %+v, want plain.txt and sub without config files", rootChildren)
	}
	for _, name := range ConfigFileNames {
		if rootNames[name] {
			t.Fatalf("root children include config file %q: %+v", name, rootChildren)
		}
	}

	subChildren := store.Children(store.Resource("sub"))
	if len(subChildren) != 1 || subChildren[0].Name != ConfigFileJSON {
		t.Fatalf("sub children = %+v, want nested config.json", subChildren)
	}
}

func TestStoreConfigGit(t *testing.T) {
	t.Run("json valid", func(t *testing.T) {
		store, root := setupStore(t)
		writeTestFile(t, filepath.Join(root, ConfigFileJSON), `{"git": {"projects/demo": {"originUrl": "https://github.com/iwwwanow/demo.git"}}}`)
		cfg, err := store.Config()
		if err != nil {
			t.Fatalf("Config error: %v", err)
		}
		want := map[string]GitRepository{"projects/demo": {OriginURL: "https://github.com/iwwwanow/demo.git"}}
		if !reflect.DeepEqual(cfg.Git, want) {
			t.Fatalf("Git = %#v, want %#v", cfg.Git, want)
		}
	})

	t.Run("yaml valid and ssh scp", func(t *testing.T) {
		store, root := setupStore(t)
		writeTestFile(t, filepath.Join(root, ConfigFileYAML), "git:\n  repo:\n    originUrl: git@github.com:iwwwanow/repo.git\n")
		cfg, err := store.Config()
		if err != nil {
			t.Fatalf("Config error: %v", err)
		}
		if cfg.Git["repo"].OriginURL != "git@github.com:iwwwanow/repo.git" {
			t.Fatalf("Git = %#v", cfg.Git)
		}
	})

	t.Run("empty or null git is defaults", func(t *testing.T) {
		for _, data := range []string{`{"git": null}`, `{"git": {}}`} {
			store, root := setupStore(t)
			writeTestFile(t, filepath.Join(root, ConfigFileJSON), data)
			cfg, err := store.Config()
			if err != nil {
				t.Fatalf("Config(%s) error: %v", data, err)
			}
			if !reflect.DeepEqual(cfg, DefaultConfig()) {
				t.Fatalf("Config(%s) = %+v, want defaults", data, cfg)
			}
		}
	})

	errorsCases := []struct {
		name string
		file string
		data string
		want string
	}{
		{"json not object", ConfigFileJSON, `{"git": []}`, "git:"},
		{"json null repo", ConfigFileJSON, `{"git": {"repo": null}}`, "expected object"},
		{"json unknown repo key", ConfigFileJSON, `{"git": {"repo": {"url": "https://example.test/r.git"}}}`, `unknown key "url"`},
		{"json wrong origin type", ConfigFileJSON, `{"git": {"repo": {"originUrl": 1}}}`, "git repo:"},
		{"json wrong repo type", ConfigFileJSON, `{"git": {"repo": "bad"}}`, "git repo:"},
		{"yaml unknown repo key", ConfigFileYAML, "git:\n  repo:\n    url: https://example.test/r.git\n", "field url not found"},
		{"invalid path", ConfigFileJSON, `{"git": {"../repo": {"originUrl": "https://example.test/r.git"}}}`, "invalid path"},
		{"dotgit segment", ConfigFileJSON, `{"git": {"a/.git": {"originUrl": "https://example.test/r.git"}}}`, "invalid path"},
		{"invalid url", ConfigFileJSON, `{"git": {"repo": {"originUrl": "https://user:pass@example.test/r.git"}}}`, "invalid originUrl"},
		{"nested repos", ConfigFileYAML, "git:\n  repo:\n    originUrl: https://example.test/r.git\n  repo/sub:\n    originUrl: https://example.test/s.git\n", "nested repositories"},
	}
	for _, tc := range errorsCases {
		t.Run(tc.name, func(t *testing.T) {
			store, root := setupStore(t)
			writeTestFile(t, filepath.Join(root, tc.file), tc.data)
			cfg, err := store.Config()
			if err == nil {
				t.Fatalf("Config expected error, got %+v", cfg)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Config error = %v, want substring %q", err, tc.want)
			}
			if !reflect.DeepEqual(cfg, DefaultConfig()) {
				t.Fatalf("Config = %+v, want defaults", cfg)
			}
		})
	}
}
