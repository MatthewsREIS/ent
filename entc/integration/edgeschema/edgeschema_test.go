// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package edgeschema

import (
	"context"
	"errors"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	"entgo.io/ent/entc/integration/edgeschema/ent"
	"entgo.io/ent/entc/integration/edgeschema/ent/attachedfile"
	"entgo.io/ent/entc/integration/edgeschema/ent/file"
	"entgo.io/ent/entc/integration/edgeschema/ent/friendship"
	"entgo.io/ent/entc/integration/edgeschema/ent/group"
	"entgo.io/ent/entc/integration/edgeschema/ent/migrate"
	"entgo.io/ent/entc/integration/edgeschema/ent/process"
	"entgo.io/ent/entc/integration/edgeschema/ent/relationship"
	"entgo.io/ent/entc/integration/edgeschema/ent/relationshipinfo"
	_ "entgo.io/ent/entc/integration/edgeschema/ent/runtime"
	"entgo.io/ent/entc/integration/edgeschema/ent/tag"
	"entgo.io/ent/entc/integration/edgeschema/ent/tweet"
	"entgo.io/ent/entc/integration/edgeschema/ent/tweetlike"
	"entgo.io/ent/entc/integration/edgeschema/ent/user"
	"entgo.io/ent/entc/integration/edgeschema/ent/usergroup"
	"entgo.io/ent/entc/integration/edgeschema/ent/usertweet"
	"entgo.io/ent/entql"

	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

func TestEdgeSchemaWithID(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx, migrate.WithGlobalUniqueID(true)))

	// Create one.
	hub, lab := client.Group.Create().With(group.Field.Name.Set("GitHub")).SaveX(ctx), client.Group.Create().With(group.Field.Name.Set("GitLab")).SaveX(ctx)
	a8m, nat := client.User.Create().With(user.Field.Name.Set("a8m"), user.Edge.Groups.AddIDs(hub.ID, lab.ID, hub.ID)).SaveX(ctx), client.User.Create().With(user.Field.Name.Set("nati"), user.Edge.Groups.AddIDs(hub.ID, hub.ID)).SaveX(ctx)
	require.Equal(t, 2, ent.QueryUserGroups(client.User, a8m).CountX(ctx), "should not create duplicates")
	require.Equal(t, 1, ent.QueryUserGroups(client.User, nat).CountX(ctx))

	// Create batch (ignore duplicate groups).
	foobar := client.User.CreateBulk(
		client.User.Create().With(user.Field.Name.Set("foo"), user.Edge.Groups.AddIDs(hub.ID, lab.ID, hub.ID, lab.ID)),
		client.User.Create().With(user.Field.Name.Set("bar"), user.Edge.Groups.AddIDs(hub.ID, lab.ID, hub.ID, hub.ID)),
	).SaveX(ctx)
	for _, u := range foobar {
		require.Equal(t, 2, ent.QueryUserGroups(client.User, u).CountX(ctx))
		require.Equal(t, 2, ent.QueryUserJoinedGroups(client.User, u).CountX(ctx))
		edges := ent.QueryUserJoinedGroups(client.User, u).AllX(ctx)
		require.False(t, edges[0].JoinedAt.IsZero())
		require.False(t, edges[1].JoinedAt.IsZero())
	}

	err = client.Group.UpdateOne(hub).With(group.Edge.Users.AddIDs(nat.ID)).Exec(ctx)
	require.True(t, ent.IsConstraintError(err), "duplicate edge error, because edge exists with a different 'joined_at' value")
	require.EqualError(t, errors.Unwrap(err), "add m2m edge for table user_groups: UNIQUE constraint failed: user_groups.user_id, user_groups.group_id")

	edges := ent.QueryUserJoinedGroups(client.User, a8m).AllX(ctx)
	require.Equal(t, a8m.ID, edges[0].UserID)
	require.Equal(t, hub.ID, edges[0].GroupID)
	require.False(t, edges[0].JoinedAt.IsZero())
	require.Equal(t, a8m.ID, edges[1].UserID)
	require.Equal(t, lab.ID, edges[1].GroupID)
	require.False(t, edges[1].JoinedAt.IsZero())
	require.Equal(t, hub.ID, ent.QueryUserGroupGroupFromQuery(ent.QueryUserJoinedGroups(client.User, a8m)).FirstIDX(ctx))
	require.Equal(t, lab.ID, ent.QueryUserGroupGroupFromQuery(ent.QueryUserJoinedGroups(client.User, a8m)).Order(ent.Desc(group.FieldID)).FirstIDX(ctx))

	edges = ent.QueryUserJoinedGroups(client.User, nat).AllX(ctx)
	require.Equal(t, nat.ID, edges[0].UserID)
	require.Equal(t, hub.ID, edges[0].GroupID)
	require.False(t, edges[0].JoinedAt.IsZero())

	err = client.User.UpdateOne(nat).With(user.Edge.Groups.AddIDs(hub.ID)).Exec(ctx)
	require.True(t, ent.IsConstraintError(err), "unique constraint failed: user_groups.user_id, user_groups.group_id")

	users := ent.WithUserJoinedGroups(client.User.Query(), func(q *ent.UserGroupQuery) { ent.WithUserGroupGroup(q) }).AllX(ctx)
	require.Equal(t, []int{a8m.ID, nat.ID}, []int{users[0].ID, users[1].ID})
	require.Equal(t, []int{hub.ID, lab.ID}, []int{users[0].Edges.JoinedGroups[0].GroupID, users[0].Edges.JoinedGroups[1].GroupID})
	require.Equal(t, []int{hub.ID, lab.ID}, []int{users[0].Edges.JoinedGroups[0].Edges.Group.ID, users[0].Edges.JoinedGroups[1].Edges.Group.ID})
	require.Equal(t, hub.ID, users[1].Edges.JoinedGroups[0].GroupID)

	// Ignore update as we already have such edge between a8m and hub.
	client.UserGroup.Create().With(usergroup.Field.UserID.Set(a8m.ID), usergroup.Field.GroupID.Set(hub.ID)).OnConflict().Ignore().ExecX(ctx)

	t1 := client.Tag.Create().With(tag.Field.Value.Set("tag")).SaveX(ctx)
	client.Group.UpdateOne(hub).With(group.Edge.Tags.AddIDs(t1.ID)).ExecX(ctx)
	require.Equal(t, 1, client.GroupTag.Query().CountX(ctx))
	client.Group.UpdateOne(hub).With(group.Edge.Tags.AddIDs(t1.ID)).ExecX(ctx)
	// Adding the same edge should not create duplicate, but also should not fail because the edge does
	// not have extra fields besides the relation tuple and the ID (that is generated by the database).
	require.Equal(t, 1, client.GroupTag.Query().CountX(ctx))
}

func TestEdgeSchemaCompositeID(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx, migrate.WithGlobalUniqueID(true)))

	tweets := client.Tweet.CreateBulk(
		client.Tweet.Create().With(tweet.Field.Text.Set("foo")),
		client.Tweet.Create().With(tweet.Field.Text.Set("bar")),
		client.Tweet.Create().With(tweet.Field.Text.Set("baz")),
	).SaveX(ctx)
	a8m := client.User.Create().With(user.Field.Name.Set("a8m"), user.Edge.LikedTweets.AddIDs(tweets[0].ID, tweets[1].ID)).SaveX(ctx)
	nat := client.User.Create().With(user.Field.Name.Set("nati"), user.Edge.LikedTweets.AddIDs(tweets[0].ID)).SaveX(ctx)
	likes := ent.QueryUserLikes(client.User, a8m).AllX(ctx)
	require.Len(t, likes, 2)
	require.Equal(t, a8m.ID, likes[0].UserID)
	require.Equal(t, tweets[0].ID, likes[0].TweetID)
	require.Equal(t, a8m.ID, likes[1].UserID)
	require.Equal(t, tweets[1].ID, likes[1].TweetID)
	ts := time.Unix(1653377090, 0)
	like := client.TweetLike.Create().With(tweetlike.Field.UserID.Set(a8m.ID), tweetlike.Field.LikedAt.Set(ts), tweetlike.Field.TweetID.Set(tweets[2].ID)).SaveX(ctx)
	require.Equal(t, a8m.ID, like.UserID)
	require.Equal(t, tweets[2].ID, like.TweetID)
	require.Equal(t, a8m.ID, ent.QueryTweetLikeUser(client.TweetLike, like).OnlyIDX(ctx))
	require.Equal(t, tweets[2].ID, ent.QueryTweetLikeTweet(client.TweetLike, like).OnlyIDX(ctx))
	require.Equal(t, 3, ent.QueryUserLikes(client.User, a8m).CountX(ctx))
	require.Equal(t, []int{tweets[0].ID, tweets[1].ID, tweets[2].ID}, ent.QueryTweetLikeTweetFromQuery(ent.QueryUserLikes(client.User, a8m)).IDsX(ctx))
	for _, k := range []*ent.TweetLike{
		ent.QueryUserLikes(client.User, a8m).Where(tweetlike.Field.LikedAt.EQ(ts)).OnlyX(ctx),
		client.TweetLike.Query().Where(tweetlike.Field.LikedAt.EQ(ts)).OnlyX(ctx),
		ent.QueryTweetLikesFromQuery(client.Tweet.Query()).Where(tweetlike.Field.LikedAt.EQ(ts)).OnlyX(ctx),
		ent.QueryTweetLikesFromQuery(client.Tweet.Query()).Where(tweetlike.Field.LikedAt.EQ(ts), tweetlike.Edge.User.HasWith(user.Field.Name.EQ(a8m.Name))).OnlyX(ctx),
		ent.QueryTweetLikesFromQuery(ent.QueryUserLikedTweetsFromQuery(client.User.Query())).Where(tweetlike.Field.LikedAt.EQ(ts), tweetlike.Edge.User.HasWith(user.Field.Name.EQ(a8m.Name))).OnlyX(ctx),
	} {
		require.Equal(t, like.UserID, k.UserID)
		require.Equal(t, like.TweetID, k.TweetID)
		require.Equal(t, like.LikedAt.Unix(), k.LikedAt.Unix())
	}
	nat = client.User.UpdateOne(nat).With(user.Edge.LikedTweets.AddIDs(like.TweetID)).SaveX(ctx)
	require.Equal(t, 2, ent.QueryUserLikes(client.User, nat).CountX(ctx))
	require.Equal(t, 5, client.TweetLike.Query().CountX(ctx))
	require.Equal(t, 3, client.TweetLike.Query().Where(tweetlike.Edge.User.HasWith(user.Field.Name.EQ(a8m.Name))).CountX(ctx))
	require.Equal(t, 2, client.TweetLike.Query().Where(tweetlike.Edge.User.HasWith(user.Field.Name.EQ(nat.Name))).CountX(ctx))

	var v []struct {
		UserID int `sql:"user_id"`
		Count  int `sql:"count"`
	}
	client.TweetLike.Query().GroupBy(tweetlike.FieldUserID).Aggregate(ent.Count()).ScanX(ctx, &v)
	require.Equal(t, a8m.ID, v[0].UserID)
	require.Equal(t, 3, v[0].Count)
	require.Equal(t, nat.ID, v[1].UserID)
	require.Equal(t, 2, v[1].Count)

	// Ignore update as we already have such edge between a8m and hub.
	client.TweetLike.Create().With(tweetlike.Field.UserID.Set(like.UserID), tweetlike.Field.TweetID.Set(like.TweetID)).OnConflict().Ignore().ExecX(ctx)
	client.TweetLike.Create().With(tweetlike.Field.UserID.Set(like.UserID), tweetlike.Field.TweetID.Set(like.TweetID)).OnConflict().DoNothing().ExecX(ctx)

	// Clean all tweet likes and create them in batch again.
	client.TweetLike.Delete().ExecX(ctx)
	likes = client.TweetLike.CreateBulk(
		client.TweetLike.Create().With(tweetlike.Field.UserID.Set(a8m.ID), tweetlike.Field.TweetID.Set(tweets[0].ID)),
		client.TweetLike.Create().With(tweetlike.Field.UserID.Set(a8m.ID), tweetlike.Field.TweetID.Set(tweets[1].ID)),
		client.TweetLike.Create().With(tweetlike.Field.UserID.Set(nat.ID), tweetlike.Field.TweetID.Set(tweets[1].ID)),
		client.TweetLike.Create().With(tweetlike.Field.UserID.Set(nat.ID), tweetlike.Field.TweetID.Set(tweets[2].ID)),
	).SaveX(ctx)
	require.Equal(t, likes[0].UserID, a8m.ID)
	require.Equal(t, likes[0].TweetID, tweets[0].ID)
	require.NotZero(t, likes[0].LikedAt)
	require.Equal(t, likes[1].UserID, a8m.ID)
	require.Equal(t, likes[1].TweetID, tweets[1].ID)
	require.NotZero(t, likes[1].LikedAt)

	require.Equal(t, likes[2].UserID, nat.ID)
	require.Equal(t, likes[2].TweetID, tweets[1].ID)
	require.NotZero(t, likes[2].LikedAt)
	require.Equal(t, likes[3].UserID, nat.ID)
	require.Equal(t, likes[3].TweetID, tweets[2].ID)
	require.NotZero(t, likes[3].LikedAt)

	affected, err := client.TweetLike.Update().With(tweetlike.Field.LikedAt.Set(time.Now())).Save(ctx)
	require.NoError(t, err)
	require.Equal(t, client.TweetLike.Query().CountX(ctx), affected, "should update all edges (table rows)")
}

func TestEdgeSchemaDefaultID(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx))

	tweet1 := client.Tweet.Create().With(tweet.Field.Text.Set("foo")).SaveX(ctx)
	tag1 := client.Tag.Create().With(tag.Field.Value.Set("1")).SaveX(ctx)
	client.Tweet.UpdateOne(tweet1).With(tweet.Edge.Tags.AddIDs(tag1.ID)).SaveX(ctx)
	require.Equal(t, tag1.ID, ent.QueryTweetTags(client.Tweet, tweet1).OnlyIDX(ctx))
	require.NotEqual(t, uuid.Nil, ent.QueryTweetTweetTags(client.Tweet, tweet1).OnlyIDX(ctx))

	tweet2 := client.Tweet.Create().With(tweet.Field.Text.Set("bar"), tweet.Edge.Tags.AddIDs(tag1.ID)).SaveX(ctx)
	require.Equal(t, tag1.ID, ent.QueryTweetTags(client.Tweet, tweet2).OnlyIDX(ctx))
	require.NotEqual(t, uuid.Nil, ent.QueryTweetTweetTags(client.Tweet, tweet2).OnlyIDX(ctx))
}

func TestEdgeSchemaBidiWithID(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx, migrate.WithGlobalUniqueID(true)))

	nat := client.User.Create().With(user.Field.Name.Set("nati")).SaveX(ctx)
	a8m := client.User.Create().With(user.Field.Name.Set("a8m"), user.Edge.Friends.AddIDs(nat.ID)).SaveX(ctx)
	for _, f1 := range []*ent.Friendship{
		ent.QueryUserFriendships(client.User, a8m).OnlyX(ctx),
		ent.QueryUserFriendshipsFromQuery(ent.QueryFriendshipFriendFromQuery(ent.QueryUserFriendships(client.User, nat))).OnlyX(ctx),
		client.Friendship.Query().Where(friendship.Edge.Friend.HasWith(user.Field.Name.EQ(nat.Name))).OnlyX(ctx),
	} {
		require.Equal(t, friendship.DefaultWeight, f1.Weight)
		require.False(t, f1.CreatedAt.IsZero())
		require.Equal(t, a8m.ID, f1.UserID)
		require.Equal(t, nat.ID, f1.FriendID)
	}
	require.Equal(t, 2, client.Friendship.Query().CountX(ctx), "bidirectional edges create 2 records in the join table")
}

func TestEdgeSchemaBidiCompositeID(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx, migrate.WithGlobalUniqueID(true)))

	u1 := client.User.Create().With(user.Field.Name.Set("u1")).SaveX(ctx)
	u2 := client.User.Create().With(user.Field.Name.Set("u2"), user.Edge.Relatives.AddIDs(u1.ID)).SaveX(ctx)
	u3 := client.User.Create().With(user.Field.Name.Set("u3"), user.Edge.Relatives.AddIDs(u2.ID)).SaveX(ctx)

	err = client.User.UpdateOne(u1).With(user.Edge.Relatives.AddIDs(u2.ID)).Exec(ctx)
	require.True(t, ent.IsConstraintError(err), "duplicate edge error, because edge may contain a different 'weight' value in the database")
	require.EqualError(t, errors.Unwrap(err), "add m2m edge for table relationships: UNIQUE constraint failed: relationships.user_id, relationships.relative_id")

	u4u5 := client.User.CreateBulk(
		client.User.Create().With(user.Field.Name.Set("u4"), user.Edge.Relatives.AddIDs(u1.ID, u2.ID, u3.ID)),
		client.User.Create().With(user.Field.Name.Set("u5"), user.Edge.Relatives.AddIDs(u1.ID, u2.ID, u3.ID)),
	).SaveX(ctx)
	for _, u := range u4u5 {
		require.Equal(t, 3, ent.QueryUserRelatives(client.User, u).CountX(ctx))
		edges := ent.QueryUserRelationship(client.User, u).AllX(ctx)
		require.Len(t, edges, 3)
		require.NotZero(t, edges[0].Weight)
		require.NotZero(t, edges[1].Weight)
		require.NotZero(t, edges[2].Weight)

		err := client.User.UpdateOne(u).With(user.Edge.Relatives.AddIDs(u3.ID)).Exec(ctx)
		require.True(t, ent.IsConstraintError(err), "duplicate edge error, because edge may contain a different 'weight' value in the database")
		require.EqualError(t, errors.Unwrap(err), "add m2m edge for table relationships: UNIQUE constraint failed: relationships.user_id, relationships.relative_id")

		// Currently, the foreign-key action is configured as "NO ACTION" rather than "CASCADE", because
		// we do not clear edge-schema records when nodes are deleted, as they are treated as real nodes
		// (with additional fields) and not just as connections. Therefore, these we clear these edges
		// before deleting the record to avoid getting constraint violation.
		client.User.UpdateOne(u).With(user.Edge.Relatives.Clear()).ExecX(ctx)
		client.User.DeleteOne(u).ExecX(ctx)
	}

	var v []struct {
		UserID int `sql:"user_id"`
		Count  int `sql:"count"`
	}
	client.Relationship.Query().GroupBy(relationship.FieldUserID).Aggregate(ent.Count()).ScanX(ctx, &v)
	require.EqualValues(
		t,
		[]struct{ UserID, Count int }{{u1.ID, 1}, {u2.ID, 2}, {u3.ID, 1}},
		v,
	)
	for _, r := range []int{
		ent.QueryRelationshipRelativeFromQuery(
			ent.QueryUserRelationship(client.User, u2).Where(relationship.Field.RelativeID.EQ(u3.ID)),
		).OnlyIDX(ctx),
		ent.QueryRelationshipRelativeFromQuery(
			ent.QueryUserRelationshipFromQuery(ent.QueryUserRelatives(client.User, u1)).Where(relationship.Field.RelativeID.NEQ(u1.ID)),
		).OnlyIDX(ctx),
		ent.QueryRelationshipRelativeFromQuery(
			ent.QueryUserRelationshipFromQuery(ent.QueryUserRelativesFromQuery(client.User.Query().Where(user.Field.ID.EQ(u1.ID)))).Where(relationship.Field.RelativeID.NEQ(u1.ID)),
		).OnlyIDX(ctx),
	} {
		require.Equal(t, u3.ID, r)
	}

	info := client.RelationshipInfo.Create().With(relationshipinfo.Field.Text.Set("u1->u2")).SaveX(ctx)
	r1 := ent.QueryUserRelationship(client.User, u1).OnlyX(ctx)
	client.Relationship.UpdateOne(r1).With(relationship.Field.InfoID.Set(info.ID)).ExecX(ctx)
	r2 := ent.WithRelationshipInfo(ent.QueryUserRelationshipFromQuery(client.User.Query()).Where(relationship.Edge.Info.Has())).OnlyX(ctx)
	require.Equal(t, r1.UserID, r2.UserID)
	require.Equal(t, r1.RelativeID, r2.RelativeID)
	require.Equal(t, info.ID, r2.Edges.Info.ID)
}

func TestEdgeSchemaForO2M(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx, migrate.WithGlobalUniqueID(true)))

	t1 := client.Tweet.Create().With(tweet.Field.Text.Set("Hello Edge Schema")).SaveX(ctx)
	a8m := client.User.Create().With(user.Field.Name.Set("a8m"), user.Edge.Tweets.AddIDs(t1.ID)).SaveX(ctx)
	require.Equal(t, t1.ID, ent.QueryUserTweets(client.User, a8m).OnlyIDX(ctx))
	_, err = client.User.Create().With(user.Field.Name.Set("nati"), user.Edge.Tweets.AddIDs(t1.ID)).Save(ctx)
	require.True(t, ent.IsConstraintError(err), "Tweet can have only one author")

	nat := client.User.Create().With(user.Field.Name.Set("nati")).SaveX(ctx)
	err = client.User.UpdateOne(nat).With(user.Edge.Tweets.AddIDs(t1.ID)).Exec(ctx)
	require.True(t, ent.IsConstraintError(err))
	err = client.UserTweet.Create().With(usertweet.Field.UserID.Set(nat.ID), usertweet.Field.TweetID.Set(t1.ID)).Exec(ctx)
	require.True(t, ent.IsConstraintError(err))

	tweets := client.Tweet.CreateBulk(
		client.Tweet.Create().With(tweet.Field.Text.Set("t1")),
		client.Tweet.Create().With(tweet.Field.Text.Set("t2")),
	).SaveX(ctx)
	client.User.UpdateOne(nat).With(user.Edge.Tweets.AddIDs(tweets[0].ID, tweets[1].ID)).ExecX(ctx)
}

func TestEdgeSchemaEntQL(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&cache=shared&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx, migrate.WithGlobalUniqueID(true)))

	tweets := client.Tweet.CreateBulk(
		client.Tweet.Create().With(tweet.Field.Text.Set("t1")),
		client.Tweet.Create().With(tweet.Field.Text.Set("t2")),
	).SaveX(ctx)
	nat := client.User.Create().With(user.Field.Name.Set("nati")).SaveX(ctx)
	a8m := client.User.Create().With(user.Field.Name.Set("a8m"), user.Edge.LikedTweets.AddIDs(tweets[0].ID, tweets[1].ID)).SaveX(ctx)

	// Using the regular fluent API.
	require.Equal(t, a8m.ID, client.User.Query().Where(user.Edge.Likes.Has()).OnlyIDX(ctx))
	require.Equal(t, nat.ID, client.User.Query().Where(user.Not(user.Edge.Likes.Has())).OnlyIDX(ctx))

	// Using EntQL.
	q1, q2 := client.User.Query(), client.User.Query()
	q1.Filter().WhereHasLikes()
	q2.Filter().Where(entql.Not(entql.HasEdge("likes")))
	require.Equal(t, a8m.ID, q1.OnlyIDX(ctx))
	require.Equal(t, nat.ID, q2.OnlyIDX(ctx))

	client.User.UpdateOne(nat).With(user.Edge.LikedTweets.AddIDs(tweets[0].ID)).ExecX(ctx)
	// Using the regular fluent API.
	require.Equal(t, 2, client.User.Query().Where(user.Edge.Likes.HasWith(tweetlike.Field.TweetID.EQ(tweets[0].ID))).CountX(ctx))
	require.Equal(t, 1, client.User.Query().Where(user.Edge.Likes.HasWith(tweetlike.Field.TweetID.EQ(tweets[1].ID))).CountX(ctx))
	// Using EntQL.
	q1, q2 = client.User.Query(), client.User.Query()
	q1.Filter().WhereHasLikesWith(tweetlike.Field.TweetID.EQ(tweets[0].ID))
	q2.Filter().Where(entql.HasEdgeWith("likes", entql.FieldEQ(tweetlike.FieldTweetID, tweets[0].ID)))
	require.Equal(t, 2, q1.CountX(ctx))
	require.Equal(t, 2, q2.CountX(ctx))
	q1, q2 = client.User.Query(), client.User.Query()
	q1.Filter().WhereHasLikesWith(tweetlike.Field.TweetID.EQ(tweets[1].ID))
	q2.Filter().Where(entql.HasEdgeWith("likes", entql.FieldEQ(tweetlike.FieldTweetID, tweets[1].ID)))
	require.Equal(t, 1, q1.CountX(ctx))
	require.Equal(t, 1, q2.CountX(ctx))

	u1 := client.User.Create().With(user.Field.Name.Set("u1")).SaveX(ctx)
	u2 := client.User.Create().With(user.Field.Name.Set("u2"), user.Edge.Relatives.AddIDs(u1.ID)).SaveX(ctx)
	client.User.Create().With(user.Field.Name.Set("u3"), user.Edge.Relatives.AddIDs(u2.ID)).ExecX(ctx)
	require.Equal(t, 4, client.Relationship.Query().CountX(ctx))
	require.Zero(t, client.Relationship.Query().Where(relationship.Edge.Info.Has()).CountX(ctx))
	ri := client.RelationshipInfo.Create().With(relationshipinfo.Field.Text.Set("parent")).SaveX(ctx)
	r := client.Relationship.Query().FirstX(ctx)
	rl1 := client.Relationship.UpdateOne(r).With(relationship.Field.InfoID.Set(ri.ID)).SaveX(ctx)
	require.Equal(t, 1, client.Relationship.Query().Where(relationship.Edge.Info.Has()).CountX(ctx))
	// Using EntQL.
	q3 := client.Relationship.Query()
	q3.Filter().WhereHasInfoWith(relationshipinfo.Field.ID.EQ(ri.ID))
	rl2 := q3.OnlyX(ctx)
	require.Equal(t, rl1.UserID, rl2.UserID)
	require.Equal(t, rl1.RelativeID, rl2.RelativeID)
	require.Equal(t, rl1.InfoID, rl2.InfoID)
}

func TestEdgeSchemaTypeMatching(t *testing.T) {
	client, err := ent.Open(dialect.SQLite, "file:ent?mode=memory&_fk=1")
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	require.NoError(t, client.Schema.Create(ctx, migrate.WithGlobalUniqueID(true)))

	files := client.File.CreateBulk(
		client.File.Create().With(file.Field.Name.Set("a")),
		client.File.Create().With(file.Field.Name.Set("b")),
		client.File.Create().With(file.Field.Name.Set("c")),
	).SaveX(ctx)
	proc := client.Process.Create().With(process.Edge.Files.AddIDs(files[0].ID, files[1].ID)).SaveX(ctx)

	// Assoc query.
	require.Equal(t, []string{"a", "b"}, ent.QueryProcessFiles(client.Process, proc).Order(ent.Asc(file.FieldName)).Select(file.FieldName).StringsX(ctx))
	require.Equal(t, []int{files[0].ID, files[1].ID}, ent.QueryProcessAttachedFiles(client.Process, proc).Order(ent.Asc(attachedfile.FieldFID)).Select(attachedfile.FieldFID).IntsX(ctx))
	require.Equal(t, []int{files[0].ID, files[1].ID}, ent.QueryAttachedFileFiFromQuery(ent.QueryProcessAttachedFiles(client.Process, proc)).IDsX(ctx))
	require.Equal(t, proc.ID, ent.QueryAttachedFileProcFromQuery(ent.QueryProcessAttachedFilesFromQuery(client.Process.Query())).OnlyIDX(ctx))

	// Inverse query.
	require.Equal(t, proc.ID, ent.QueryFileProcesses(client.File, files[0]).OnlyIDX(ctx))
	require.Equal(t, proc.ID, ent.QueryFileProcesses(client.File, files[1]).OnlyIDX(ctx))
	require.False(t, ent.QueryFileProcesses(client.File, files[2]).ExistX(ctx))
	require.Equal(t, []int{files[0].ID, files[1].ID}, ent.QueryProcessFilesFromQuery(ent.QueryFileProcessesFromQuery(client.File.Query())).IDsX(ctx))
	require.Equal(t, []int{files[0].ID, files[1].ID}, ent.QueryAttachedFileFiFromQuery(ent.QueryProcessAttachedFilesFromQuery(ent.QueryFileProcessesFromQuery(client.File.Query()))).IDsX(ctx))

	// Edge schema query and mutation.
	require.Equal(t, []int{files[0].ID, files[1].ID}, ent.QueryAttachedFileFiFromQuery(client.AttachedFile.Query()).IDsX(ctx))
	require.Equal(t, []int{files[0].ID, files[1].ID}, ent.QueryProcessFilesFromQuery(ent.QueryAttachedFileProcFromQuery(client.AttachedFile.Query())).IDsX(ctx))
	require.Equal(t, proc.ID, ent.QueryAttachedFileProcFromQuery(client.AttachedFile.Query()).OnlyIDX(ctx))
	af := client.AttachedFile.Create().With(attachedfile.Edge.Fi.SetID(files[2].ID), attachedfile.Field.ProcID.Set(proc.ID)).SaveX(ctx)
	require.Equal(t, proc.ID, ent.QueryAttachedFileProc(client.AttachedFile, af).OnlyIDX(ctx))
	require.Equal(t, files[2].ID, ent.QueryAttachedFileFi(client.AttachedFile, af).OnlyIDX(ctx))
	require.Equal(t, []int{files[0].ID, files[1].ID, files[2].ID}, ent.QueryAttachedFileFiFromQuery(client.AttachedFile.Query()).IDsX(ctx))
	require.Equal(t, files[2].ID, ent.QueryProcessFilesFromQuery(ent.QueryAttachedFileProcFromQuery(client.AttachedFile.Query())).Where(file.Field.Name.EQ(files[2].Name)).OnlyIDX(ctx))
}
