// Package crossmodelsearch searches through several models at once and
// returns one ordered, paginated list of mixed models, for Laravel Go.
//
// Start a search with the terms, add each model with the columns to search
// through, and run it:
//
//	hits, err := crossmodelsearch.New("howto").
//		Add[models.Post]("title").
//		Add[models.Video]("title", "subtitle").
//		OrderByDesc().
//		Paginate(r, r.Page(15))
//	if err != nil {
//		return web.Fail(err)
//	}
//
// Each result is a model, so a type switch handles each kind:
//
//	for _, hit := range hits.Items() {
//		switch hit := hit.(type) {
//		case models.Post:
//			fmt.Println("Post:", hit.Title)
//		case models.Video:
//			fmt.Println("Video:", hit.Title)
//		}
//	}
//
// One union query finds the results: each model's query selects the model's
// key and its order column, and the database orders and paginates the
// combined rows. The search then loads the models of each type with one
// query each, through the query you passed to [Search.AddQuery], so its eager
// loads apply, and returns them in the union's order.
package crossmodelsearch
