package usecase

import "context"

// Categories returns the tree: the categories at the top, each with its children, both ordered by name. It returns
// the store's error when it fails.
func (u *CategoryUsecase) Categories(ctx context.Context) ([]CategoryView, error) {
	categories, err := u.categories.List(ctx)
	if err != nil {
		return nil, err
	}

	children := make(map[string][]CategoryView)
	for i := range categories {
		if view := categoryViewOf(&categories[i]); view.ParentID != "" {
			children[view.ParentID] = append(children[view.ParentID], view)
		}
	}
	var tree []CategoryView
	for i := range categories {
		if view := categoryViewOf(&categories[i]); view.ParentID == "" {
			view.Children = children[view.ID]
			tree = append(tree, view)
		}
	}
	return tree, nil
}
