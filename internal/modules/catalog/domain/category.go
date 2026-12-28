package domain

import "strings"

// Category groups products. The tree is one level deep: a category at the top may have children, and a child has none.
// Its state changes only through NewCategory and its methods.
type Category struct {
	id       string
	name     string
	parentID string
}

// CategoryStored is the state of a category as a store keeps it. ParentID is "" for a category at the top.
type CategoryStored struct {
	ID       string
	Name     string
	ParentID string
}

// NewCategory returns a category under the one with the ID parentID, or at the top when it is "", with the name
// trimmed. It returns ErrInvalidCategoryName unless the name is 1 to 100 characters on one line. Whether the parent
// can take a child is for the store to say.
func NewCategory(id, name, parentID string) (*Category, error) {
	category := &Category{id: id}
	if err := category.Change(name, parentID); err != nil {
		return nil, err
	}
	return category, nil
}

// RestoreCategory returns the category a store kept as stored. It is for gateways that load stored categories, not a
// way to create one: it does not check the rules again.
func RestoreCategory(stored CategoryStored) *Category {
	return &Category{id: stored.ID, name: stored.Name, parentID: stored.ParentID}
}

// Stored returns the category's state as a store keeps it, for a gateway that saves the category.
func (c *Category) Stored() CategoryStored {
	return CategoryStored{ID: c.id, Name: c.name, ParentID: c.parentID}
}

// ID returns the category's identifier.
func (c *Category) ID() string { return c.id }

// Name returns the category's name.
func (c *Category) Name() string { return c.name }

// ParentID returns the ID of the category it is under, or "" at the top.
func (c *Category) ParentID() string { return c.parentID }

// Change replaces the name and the parent. It returns ErrInvalidCategoryName as NewCategory does, and
// ErrInvalidParent for the category itself as its parent, with nothing changed.
func (c *Category) Change(name, parentID string) error {
	name = strings.TrimSpace(name)
	if !validLine(name, maxCategoryNameLen) {
		return ErrInvalidCategoryName
	}
	if parentID == c.id {
		return ErrInvalidParent
	}

	c.name, c.parentID = name, parentID
	return nil
}
