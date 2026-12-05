package server

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/assets"
)

func loadCategoryPackets(archive *commonAssetArchive) ([]packet.Packet, error) {
	registries := [...]struct {
		dir string
		id  uint32
	}{
		{"Server/Item/Category/CreativeLibrary/", assets.ItemCategoriesID},
		{"Server/Item/Category/Fieldcraft/", assets.FieldcraftCategoriesID},
	}

	packets := make([]packet.Packet, 0, len(registries)+1)
	keys := make(map[string]struct{})
	for _, registry := range registries {
		categories, err := loadItemCategories(archive, registry.dir)
		if err != nil {
			return nil, err
		}
		pkt, err := assets.CategoryRegistry(registry.id, categories)
		if err != nil {
			return nil, fmt.Errorf("encode categories from %s: %w", registry.dir, err)
		}
		packets = append(packets, pkt)
		for _, category := range categories {
			addCategoryTranslationKeys(keys, category)
		}
	}

	translations, err := loadCategoryTranslations(archive, keys)
	if err != nil {
		return nil, err
	}
	return append(packets, &assets.UpdateTranslations{
		Type:         assets.UpdateInit,
		Translations: translations,
	}), nil
}

func loadItemCategories(archive *commonAssetArchive, dir string) ([]assets.ItemCategory, error) {
	var categories []assets.ItemCategory
	ids := make(map[string]struct{})
	for _, file := range archive.File {
		if !strings.HasPrefix(file.Name, dir) || !strings.HasSuffix(file.Name, ".json") || !file.Mode().IsRegular() {
			continue
		}
		data, err := fs.ReadFile(&archive.Reader, file.Name)
		if err != nil {
			return nil, err
		}
		var category assets.ItemCategory
		if err := json.Unmarshal(data, &category); err != nil {
			return nil, fmt.Errorf("decode %s: %w", file.Name, err)
		}
		if category.ID == "" {
			category.ID = strings.TrimSuffix(path.Base(file.Name), ".json")
		}
		if _, exists := ids[category.ID]; exists {
			return nil, fmt.Errorf("duplicate category ID %q in %s", category.ID, dir)
		}
		ids[category.ID] = struct{}{}
		sortChildCategories(category.Children)
		categories = append(categories, category)
	}
	if len(categories) == 0 {
		return nil, fmt.Errorf("no category definitions under %s in Assets.zip", dir)
	}
	slices.SortFunc(categories, func(a, b assets.ItemCategory) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return categories, nil
}

func sortChildCategories(categories []assets.ItemCategory) {
	slices.SortStableFunc(categories, func(a, b assets.ItemCategory) int {
		return cmp.Compare(a.Order, b.Order)
	})
	for _, category := range categories {
		sortChildCategories(category.Children)
	}
}

func addCategoryTranslationKeys(keys map[string]struct{}, category assets.ItemCategory) {
	if category.Name != nil {
		keys[*category.Name] = struct{}{}
	}
	for _, sub := range category.SubCategories {
		if sub.Name != nil {
			keys[*sub.Name] = struct{}{}
		}
		if sub.Description != nil {
			keys[*sub.Description] = struct{}{}
		}
	}
	for _, child := range category.Children {
		addCategoryTranslationKeys(keys, child)
	}
}

// loadCategoryTranslations reads only the fallback labels referenced by the category packets
func loadCategoryTranslations(archive fs.FS, keys map[string]struct{}) (map[string]string, error) {
	const filename = "Server/Languages/en-US/server.lang"
	translations := make(map[string]string)
	if len(keys) == 0 {
		return translations, nil
	}

	file, err := archive.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("load category translations: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	escapes := strings.NewReplacer("\\n", "\n", "\\t", "\t")
	var key string
	var value strings.Builder
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		start := key == ""
		if start {
			name, text, ok := strings.Cut(line, "=")
			if !ok || strings.TrimSpace(name) == "" {
				continue
			}
			key = "server." + strings.TrimSpace(name)
			line = strings.TrimSpace(text)
		}

		text, continued := strings.CutSuffix(line, "\\")
		if _, wanted := keys[key]; wanted {
			if start && !continued && len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
				text = text[1 : len(text)-1]
			}
			value.WriteString(text)
		}
		if !continued {
			if _, wanted := keys[key]; wanted {
				if _, found := translations[key]; !found {
					translations[key] = escapes.Replace(value.String())
				}
			}
			key = ""
			value.Reset()
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", filename, err)
	}
	if _, wanted := keys[key]; wanted {
		if _, found := translations[key]; !found {
			translations[key] = escapes.Replace(value.String())
		}
	}
	return translations, nil
}
