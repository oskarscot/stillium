package assets

import (
	"encoding/binary"
	"fmt"

	"github.com/oskarscot/stillium/internal/packet"
	"github.com/oskarscot/stillium/internal/packet/internal/wire"
)

const (
	ItemCategoriesID       = 56
	FieldcraftCategoriesID = 58
	maxCategoryFieldSize   = 4096000
)

type ItemCategory struct {
	ID              string
	Name            *string
	Icon            *string
	Order           int32
	InfoDisplayMode string
	Children        []ItemCategory
	SubCategories   []ItemSubCategory
}

type ItemSubCategory struct {
	ID          string
	Name        *string
	Description *string
	Order       int32
}

func CategoryRegistry(id uint32, categories []ItemCategory) (packet.Packet, error) {
	w := wire.NewWriter(2)
	w.Header()[0] = 1
	w.Header()[1] = byte(UpdateInit)
	if err := w.VarInt(len(categories), maxCategoryFieldSize, "Categories"); err != nil {
		return nil, err
	}
	for _, category := range categories {
		var err error
		w.Data, err = category.appendTo(w.Data)
		if err != nil {
			return nil, err
		}
	}
	return registryPacket(id, w.Data)
}

func (c ItemCategory) appendTo(data []byte) ([]byte, error) {
	if c.ID == "" {
		return nil, fmt.Errorf("category is missing an ID")
	}
	w := wire.AppendWriter(data, 26)
	binary.LittleEndian.PutUint32(w.Header()[1:5], uint32(c.Order))
	switch c.InfoDisplayMode {
	case "", "Tooltip":
		w.Header()[5] = 0
	case "Adjacent":
		w.Header()[5] = 1
	case "None":
		w.Header()[5] = 2
	default:
		return nil, fmt.Errorf("category %q has unknown info display mode %q", c.ID, c.InfoDisplayMode)
	}
	if err := w.OptionalString(6, 0, maxCategoryFieldSize, "Category ID", &c.ID); err != nil {
		return nil, err
	}
	if err := w.OptionalString(10, 1, maxCategoryFieldSize, "Category name", c.Name); err != nil {
		return nil, err
	}
	if err := w.OptionalString(14, 2, maxCategoryFieldSize, "Category icon", c.Icon); err != nil {
		return nil, err
	}

	w.Field(18, 3, len(c.Children) != 0)
	if len(c.Children) != 0 {
		if err := w.VarInt(len(c.Children), maxCategoryFieldSize, "Child categories"); err != nil {
			return nil, err
		}
		for _, child := range c.Children {
			var err error
			w.Data, err = child.appendTo(w.Data)
			if err != nil {
				return nil, fmt.Errorf("child of category %q: %w", c.ID, err)
			}
		}
	}
	w.Field(22, 4, len(c.SubCategories) != 0)
	if len(c.SubCategories) != 0 {
		if err := w.VarInt(len(c.SubCategories), maxCategoryFieldSize, "Subcategories"); err != nil {
			return nil, err
		}
		for _, sub := range c.SubCategories {
			var err error
			w.Data, err = sub.appendTo(w.Data)
			if err != nil {
				return nil, fmt.Errorf("subcategory of %q: %w", c.ID, err)
			}
		}
	}
	return w.Data, nil
}

func (c ItemSubCategory) appendTo(data []byte) ([]byte, error) {
	if c.ID == "" {
		return nil, fmt.Errorf("subcategory is missing an ID")
	}
	w := wire.AppendWriter(data, 17)
	binary.LittleEndian.PutUint32(w.Header()[1:5], uint32(c.Order))
	if err := w.OptionalString(5, 0, maxCategoryFieldSize, "Subcategory ID", &c.ID); err != nil {
		return nil, err
	}
	if err := w.OptionalString(9, 1, maxCategoryFieldSize, "Subcategory name", c.Name); err != nil {
		return nil, err
	}
	if err := w.OptionalString(13, 2, maxCategoryFieldSize, "Subcategory description", c.Description); err != nil {
		return nil, err
	}
	return w.Data, nil
}
