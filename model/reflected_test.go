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
	describe := func(t *testing.T, of reflect.Type, name string) model.Relationship {
		t.Helper()
		relationships, err := model.Relationships(of)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range relationships {
			if r.Name == name {
				return r
			}
		}
		t.Fatalf("%s has no relationship %s", of, name)
		return model.Relationship{}
	}
	user, article := reflect.TypeFor[User](), reflect.TypeFor[Article]()
	episode, video, topic, remark := reflect.TypeFor[Episode](), reflect.TypeFor[Video](), reflect.TypeFor[Topic](), reflect.TypeFor[Remark]()

	for _, c := range []struct {
		name  string
		of    reflect.Type
		field string
		want  model.Relationship
	}{
		{"has_many", user, "Articles", model.Relationship{Name: "articles", Kind: "has_many", Related: article, LocalKey: "id", RemoteKey: "modeltest_articles.user_id"}},
		{"has_many with keys", user, "Authored", model.Relationship{Name: "authored", Kind: "has_many", Related: article, LocalKey: "email", RemoteKey: "modeltest_articles.author_email"}},
		{"has_one", user, "Profile", model.Relationship{Name: "profile", Kind: "has_one", Related: reflect.TypeFor[Profile](), LocalKey: "id", RemoteKey: "modeltest_profiles.user_id"}},
		{"scope", user, "PopularArticles", model.Relationship{Name: "popular_articles", Kind: "has_many", Related: article, LocalKey: "id", RemoteKey: "modeltest_articles.user_id", Scope: "Popular"}},
		{"of_many latest", user, "LatestArticle", model.Relationship{Name: "latest_article", Kind: "has_one", Related: article, LocalKey: "id", RemoteKey: "modeltest_articles.user_id", OfMany: &model.OfMany{Desc: true}}},
		{"of_many min", user, "LeastVoted", model.Relationship{Name: "least_voted", Kind: "has_one", Related: article, LocalKey: "id", RemoteKey: "modeltest_articles.user_id", OfMany: &model.OfMany{Column: "votes"}}},
		{"has_many_through", user, "ArticleComments", model.Relationship{Name: "article_comments", Kind: "has_many_through", Related: reflect.TypeFor[Comment](), LocalKey: "id", RemoteKey: "modeltest_articles.user_id", Through: []string{"articles", "comments"}}},
		{"belongs_to", article, "Editor", model.Relationship{Name: "editor", Kind: "belongs_to", Related: user, LocalKey: "editor_id", RemoteKey: "modeltest_users.id"}},
		{"belongs_to with keys", article, "Author", model.Relationship{Name: "author", Kind: "belongs_to", Related: user, LocalKey: "author_email", RemoteKey: "modeltest_users.email"}},
		{"belongs_to_many", article, "Tags", model.Relationship{Name: "tags", Kind: "belongs_to_many", Related: reflect.TypeFor[Tag](), LocalKey: "id", RemoteKey: "article_tag.article_id", JoinTable: &model.JoinTable{Table: "article_tag", ParentColumn: "article_id", RelatedColumn: "tag_id"}}},
		{"belongs_to_many with columns", article, "Labels", model.Relationship{Name: "labels", Kind: "belongs_to_many", Related: reflect.TypeFor[Tag](), LocalKey: "id", RemoteKey: "modeltest_labels.post_id", JoinTable: &model.JoinTable{Table: "modeltest_labels", ParentColumn: "post_id", RelatedColumn: "label_id"}}},
		{"belongs_to_many with join rows", article, "Taggings", model.Relationship{Name: "taggings", Kind: "belongs_to_many", Related: reflect.TypeFor[Tag](), LocalKey: "id", RemoteKey: "article_tag.article_id", JoinTable: &model.JoinTable{Table: "article_tag", ParentColumn: "article_id", RelatedColumn: "tag_id"}}},
		{"morph_many", episode, "Remarks", model.Relationship{Name: "remarks", Kind: "morph_many", Related: remark, LocalKey: "id", RemoteKey: "morphtest_remarks.commentable_id", Morph: &model.Morph{Column: "morphtest_remarks.commentable_type", Name: "episode"}}},
		{"morph_many of a named model", video, "Remarks", model.Relationship{Name: "remarks", Kind: "morph_many", Related: remark, LocalKey: "id", RemoteKey: "morphtest_remarks.commentable_id", Morph: &model.Morph{Column: "morphtest_remarks.commentable_type", Name: "clip"}}},
		{"morph_one", episode, "Cover", model.Relationship{Name: "cover", Kind: "morph_one", Related: reflect.TypeFor[Cover](), LocalKey: "id", RemoteKey: "morphtest_covers.imageable_id", Morph: &model.Morph{Column: "morphtest_covers.imageable_type", Name: "episode"}}},
		{"morph_to", remark, "Commentable", model.Relationship{Name: "commentable", Kind: "morph_to", Related: reflect.TypeFor[Commentable](), LocalKey: "commentable_id", Morph: &model.Morph{Column: "morphtest_remarks.commentable_type"}}},
		{"morph_to_many", episode, "Topics", model.Relationship{Name: "topics", Kind: "morph_to_many", Related: topic, LocalKey: "id", RemoteKey: "topicables.topicable_id", JoinTable: &model.JoinTable{Table: "topicables", ParentColumn: "topicable_id", RelatedColumn: "topic_id"}, Morph: &model.Morph{Column: "topicables.topicable_type", Name: "episode"}}},
		{"morphed_by_many", topic, "Videos", model.Relationship{Name: "videos", Kind: "morphed_by_many", Related: video, LocalKey: "id", RemoteKey: "topicables.topic_id", JoinTable: &model.JoinTable{Table: "topicables", ParentColumn: "topic_id", RelatedColumn: "topicable_id"}, Morph: &model.Morph{Column: "topicables.topicable_type", Name: "clip"}}},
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

func TestTableMorphNameOfAndRelationshipsOfOtherTypes(t *testing.T) {
	if table, err := model.Table(reflect.TypeFor[User]()); err != nil || table != "modeltest_users" {
		t.Errorf("Table(User) is %q (%v), want modeltest_users", table, err)
	}
	if table, err := model.Table(reflect.TypeFor[Profile]()); err != nil || table != "modeltest_profiles" {
		t.Errorf("Table(Profile) is %q (%v), want modeltest_profiles", table, err)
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
			if _, err := model.Table(of); err == nil || !strings.HasPrefix(err.Error(), "model: ") {
				t.Errorf("Table returned %v, want an error", err)
			}
			if _, err := model.Relationships(of); err == nil || !strings.HasPrefix(err.Error(), "model: ") {
				t.Errorf("Relationships returned %v, want an error", err)
			}
		})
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
		for _, name := range []string{"profile", "articles", "authored"} {
			joinsLikeHas[User](t, conn, name)
		}
		for _, name := range []string{"user", "editor", "author", "comments", "tags", "labels"} {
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
// what Relationships, Table, and KeyField describe, and checks that the
// join keeps the same models as Has.
func joinsLikeHas[T any](t *testing.T, conn *db.DB, name string) {
	t.Helper()
	ctx := conn.Context(t.Context())
	of := reflect.TypeFor[T]()
	want, err := model.Query[T]().Has(name).OrderBy("id").Pluck[int64](ctx, "id")
	if err != nil {
		t.Fatal(err)
	}
	table, err := model.Table(of)
	if err != nil {
		t.Fatal(err)
	}
	relationships, err := model.Relationships(of)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(relationships, func(r model.Relationship) bool { return r.Name == name })
	if i < 0 {
		t.Fatalf("%s has no relationship %s", of.Name(), name)
	}
	r := relationships[i]
	relatedTable, err := model.Table(r.Related)
	if err != nil {
		t.Fatal(err)
	}
	key, err := model.KeyField(r.Related)
	if err != nil {
		t.Fatal(err)
	}
	relatedKey := relatedTable + "." + db.ColumnName(key.Name)

	q := db.Table(table).On(conn).Select(table + ".id").Distinct().OrderBy(table + ".id")
	if r.JoinTable != nil {
		q = q.Join(r.JoinTable.Table, r.RemoteKey, "=", table+"."+r.LocalKey).
			Join(relatedTable, relatedKey, "=", r.JoinTable.Table+"."+r.JoinTable.RelatedColumn)
	} else {
		q = q.Join(relatedTable, r.RemoteKey, "=", table+"."+r.LocalKey)
	}
	if r.Morph != nil {
		q = q.Where(r.Morph.Column, "=", r.Morph.Name)
	}

	got, err := q.Pluck[int64](ctx, table+".id")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("%s's %s: the described join keeps other models than Has (-Has +join):\n%s", of.Name(), name, diff)
	}
}
