package model_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

func TestRelationshipsDescribeAModelsRelationships(t *testing.T) {
	user, article := reflect.TypeFor[User](), reflect.TypeFor[Article]()
	episode, video, topic, remark := reflect.TypeFor[Episode](), reflect.TypeFor[Video](), reflect.TypeFor[Topic](), reflect.TypeFor[Remark]()

	for _, c := range []struct {
		name  string
		of    reflect.Type
		field string
		want  model.Relationship
	}{
		{"has_many", user, "Articles", model.Relationship{Name: "articles", Kind: model.HasMany, Related: article, LocalKey: "id", RemoteKey: "user_id"}},
		{"has_many with keys", user, "Authored", model.Relationship{Name: "authored", Kind: model.HasMany, Related: article, LocalKey: "email", RemoteKey: "author_email"}},
		{"has_one", user, "Profile", model.Relationship{Name: "profile", Kind: model.HasOne, Related: reflect.TypeFor[Profile](), LocalKey: "id", RemoteKey: "user_id"}},
		{"scope", user, "PopularArticles", model.Relationship{Name: "popular_articles", Kind: model.HasMany, Related: article, LocalKey: "id", RemoteKey: "user_id", Scope: "Popular"}},
		{"of_many latest", user, "LatestArticle", model.Relationship{Name: "latest_article", Kind: model.HasOne, Related: article, LocalKey: "id", RemoteKey: "user_id", OfMany: &model.OfMany{Desc: true}}},
		{"of_many min", user, "LeastVoted", model.Relationship{Name: "least_voted", Kind: model.HasOne, Related: article, LocalKey: "id", RemoteKey: "user_id", OfMany: &model.OfMany{Column: "votes"}}},
		{"has_many_through", user, "ArticleComments", model.Relationship{Name: "article_comments", Kind: model.HasManyThrough, Related: reflect.TypeFor[Comment](), Through: []string{"articles", "comments"}}},
		{"has_one_through", user, "LatestComment", model.Relationship{Name: "latest_comment", Kind: model.HasOneThrough, Related: reflect.TypeFor[Comment](), Through: []string{"articles", "comments"}, OfMany: &model.OfMany{Desc: true}}},
		{"belongs_to", article, "Editor", model.Relationship{Name: "editor", Kind: model.BelongsTo, Related: user, LocalKey: "editor_id", RemoteKey: "id"}},
		{"belongs_to with keys", article, "Author", model.Relationship{Name: "author", Kind: model.BelongsTo, Related: user, LocalKey: "author_email", RemoteKey: "email"}},
		{"belongs_to_many", article, "Tags", model.Relationship{Name: "tags", Kind: model.BelongsToMany, Related: reflect.TypeFor[Tag](), LocalKey: "id", RemoteKey: "article_id", JoinTable: &model.JoinTable{Table: "article_tag", ParentColumn: "article_id", RelatedColumn: "tag_id", RelatedKey: "id"}}},
		{"belongs_to_many with columns", article, "Labels", model.Relationship{Name: "labels", Kind: model.BelongsToMany, Related: reflect.TypeFor[Tag](), LocalKey: "id", RemoteKey: "post_id", JoinTable: &model.JoinTable{Table: "modeltest_labels", ParentColumn: "post_id", RelatedColumn: "label_id", RelatedKey: "id"}}},
		{"belongs_to_many with join rows", article, "Taggings", model.Relationship{Name: "taggings", Kind: model.BelongsToMany, Related: reflect.TypeFor[Tag](), LocalKey: "id", RemoteKey: "article_id", JoinTable: &model.JoinTable{Table: "article_tag", ParentColumn: "article_id", RelatedColumn: "tag_id", RelatedKey: "id"}}},
		{"morph_many", episode, "Remarks", model.Relationship{Name: "remarks", Kind: model.MorphMany, Related: remark, LocalKey: "id", RemoteKey: "commentable_id", Morph: &model.Morph{Column: "commentable_type", Name: "episode"}}},
		{"morph_many of a named model", video, "Remarks", model.Relationship{Name: "remarks", Kind: model.MorphMany, Related: remark, LocalKey: "id", RemoteKey: "commentable_id", Morph: &model.Morph{Column: "commentable_type", Name: "clip"}}},
		{"morph_one", episode, "Cover", model.Relationship{Name: "cover", Kind: model.MorphOne, Related: reflect.TypeFor[Cover](), LocalKey: "id", RemoteKey: "imageable_id", Morph: &model.Morph{Column: "imageable_type", Name: "episode"}}},
		{"morph_to", remark, "Commentable", model.Relationship{Name: "commentable", Kind: model.MorphTo, Related: reflect.TypeFor[Commentable](), LocalKey: "commentable_id", Morph: &model.Morph{Column: "commentable_type"}}},
		{"morph_to_many", episode, "Topics", model.Relationship{Name: "topics", Kind: model.MorphToMany, Related: topic, LocalKey: "id", RemoteKey: "topicable_id", JoinTable: &model.JoinTable{Table: "topicables", ParentColumn: "topicable_id", RelatedColumn: "topic_id", RelatedKey: "id"}, Morph: &model.Morph{Column: "topicable_type", Name: "episode"}}},
		{"morphed_by_many", topic, "Videos", model.Relationship{Name: "videos", Kind: model.MorphedByMany, Related: video, LocalKey: "id", RemoteKey: "topic_id", JoinTable: &model.JoinTable{Table: "topicables", ParentColumn: "topic_id", RelatedColumn: "topicable_id", RelatedKey: "id"}, Morph: &model.Morph{Column: "topicable_type", Name: "clip"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := describe(t, c.of, c.want.Name)
			if diff := cmp.Diff(c.want, got, cmpopts.IgnoreFields(model.Relationship{}, "Field"), cmp.Comparer(func(a, b reflect.Type) bool { return a == b })); diff != "" {
				t.Errorf("relationship differs (-want +got):\n%s", diff)
			}
			want, _ := c.of.FieldByName(c.field)
			if got.Field.Name != c.field || !reflect.DeepEqual(got.Field.Index, want.Index) {
				t.Errorf("Field is %s at %v, want %s at %v", got.Field.Name, got.Field.Index, c.field, want.Index)
			}
		})
	}

	// Aggregate fields, such as CommentsCount, aren't relationships.
	relationships, err := model.Relationships(article)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range relationships {
		names = append(names, r.Name)
	}
	if diff := cmp.Diff([]string{"user", "editor", "author", "comments", "tags", "labels", "taggings", "stamped", "pinned_tags"}, names); diff != "" {
		t.Errorf("names differ (-want +got):\n%s", diff)
	}

	// Changing a description doesn't change the next one.
	relationships[0].Field.Index[0] = 99
	if again, _ := model.Relationships(article); again[0].Field.Index[0] == 99 {
		t.Error("changing a relationship's Field.Index changed the model's")
	}
}

func TestTableOfMorphNameOfAndRelationshipsOfOtherTypes(t *testing.T) {
	if table, err := model.TableOf(reflect.TypeFor[User]()); err != nil || table != "modeltest_users" {
		t.Errorf("TableOf(User) is %q (%v), want modeltest_users", table, err)
	}
	if table, err := model.TableOf(reflect.TypeFor[Profile]()); err != nil || table != "modeltest_profiles" {
		t.Errorf("TableOf(Profile) is %q (%v), want modeltest_profiles", table, err)
	}
	if got := model.MorphNameOf(reflect.TypeFor[Video]()); got != "clip" {
		t.Errorf("MorphNameOf(Video) is %q, want clip from its MorphName method", got)
	}
	if got := model.MorphNameOf(reflect.TypeFor[Episode]()); got != model.MorphName[Episode]() || got != "episode" {
		t.Errorf("MorphNameOf(Episode) is %q, want episode, as MorphName returns", got)
	}

	for name, of := range map[string]reflect.Type{
		"not a struct":   reflect.TypeFor[int](),
		"no ID":          reflect.TypeFor[struct{ Name string }](),
		"holds join row": reflect.TypeFor[ArticleTag](),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := model.TableOf(of); err == nil || !strings.HasPrefix(err.Error(), "model: ") {
				t.Errorf("TableOf returned %v, want an error", err)
			}
			if _, err := model.Relationships(of); err == nil || !strings.HasPrefix(err.Error(), "model: ") {
				t.Errorf("Relationships returned %v, want an error", err)
			}
		})
	}

	key, _ := model.KeyField(reflect.TypeFor[User]())
	key.Index[0] = 99
	if again, err := model.KeyField(reflect.TypeFor[User]()); err != nil || again.Index[0] == 99 {
		t.Errorf("changing KeyField's Index changed the model's: %v (%v)", again.Index, err)
	}

	if relationships, err := model.Relationships(reflect.TypeFor[Profile]()); err != nil || len(relationships) != 0 {
		t.Errorf("Relationships(Profile) is %v (%v), want none", relationships, err)
	}
}

// TestRelationshipsDescribeTheRowsTheRelationshipReads joins each
// relationship's rows from its description alone, as a package that knows
// models only by reflection would, and checks that the join keeps the same
// models as Has.
func TestRelationshipsDescribeTheRowsTheRelationshipReads(t *testing.T) {
	each(t, func(t *testing.T, conn *db.DB) {
		related(t, conn)
		for _, name := range []string{"profile", "articles", "authored", "article_comments", "latest_comment"} {
			joinsLikeHas[User](t, conn, name)
		}
		for _, name := range []string{"user", "editor", "author", "comments", "tags", "labels", "taggings"} {
			joinsLikeHas[Article](t, conn, name)
		}
	})
}

// TestRelationshipsDescribePolymorphicRows checks the polymorphic
// relationships as TestRelationshipsDescribeTheRowsTheRelationshipReads
// checks the others. An episode and a video share an ID, so a join that
// leaves out the type column keeps the wrong models.
func TestRelationshipsDescribePolymorphicRows(t *testing.T) {
	each(t, func(t *testing.T, conn *db.DB) {
		conn, _ = morphed(t, conn)
		for _, name := range []string{"remarks", "cover", "topics"} {
			joinsLikeHas[Episode](t, conn, name)
		}
		for _, name := range []string{"remarks", "topics"} {
			joinsLikeHas[Video](t, conn, name)
		}
		for _, name := range []string{"episodes", "videos"} {
			joinsLikeHas[Topic](t, conn, name)
		}
	})
}

// joinsLikeHas joins the rows of T's relationship called name using only
// what Relationships, TableOf, and KeyField describe, and checks that the
// join keeps the same models as Has. An of_many relationship keeps the
// models that have any related row, as Has does.
func joinsLikeHas[T any](t *testing.T, conn *db.DB, name string) {
	t.Helper()
	ctx := conn.Context(t.Context())
	of := reflect.TypeFor[T]()
	want, err := model.Query[T]().Has(name).OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	table := tableOf(t, of)
	q := db.Table(table).On(conn).Select(table + ".id").Distinct().OrderBy(table + ".id")
	q, _ = joinDescribed(t, q, of, table, describe(t, of, name))

	got, err := q.Pluck[int64](ctx, table+".id")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("%s's %s: the described join keeps other models than Has (-Has +join):\n%s", of.Name(), name, diff)
	}
}

// joinDescribed adds to q, which reads from's rows of model of, the joins
// that reach r's rows, following a through relationship's relationships,
// and returns the table of the related rows.
func joinDescribed(t *testing.T, q *db.Query, of reflect.Type, from string, r model.Relationship) (*db.Query, string) {
	t.Helper()
	if r.Through != nil {
		first := describe(t, of, r.Through[0])
		q, intermediate := joinDescribed(t, q, of, from, first)
		return joinDescribed(t, q, first.Related, intermediate, describe(t, first.Related, r.Through[1]))
	}

	related := tableOf(t, r.Related)
	morphTable := related
	if r.JoinTable != nil {
		join := r.JoinTable
		q = q.Join(join.Table, join.Table+"."+r.RemoteKey, "=", from+"."+r.LocalKey).
			Join(related, related+"."+join.RelatedKey, "=", join.Table+"."+join.RelatedColumn)
		morphTable = join.Table
	} else {
		q = q.Join(related, related+"."+r.RemoteKey, "=", from+"."+r.LocalKey)
	}
	if r.Morph != nil {
		q = q.Where(morphTable+"."+r.Morph.Column, "=", r.Morph.Name)
	}

	return q, related
}

func describe(t *testing.T, of reflect.Type, name string) model.Relationship {
	t.Helper()
	relationships, err := model.Relationships(of)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(relationships, func(r model.Relationship) bool { return r.Name == name })
	if i < 0 {
		t.Fatalf("%s has no relationship %s", of.Name(), name)
	}

	return relationships[i]
}

func tableOf(t *testing.T, of reflect.Type) string {
	t.Helper()
	table, err := model.TableOf(of)
	if err != nil {
		t.Fatal(err)
	}

	return table
}
