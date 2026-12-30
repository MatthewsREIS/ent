// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"entgo.io/ent/examples/m2m2types/ent"
	"entgo.io/ent/examples/m2m2types/ent/group"
	"entgo.io/ent/examples/m2m2types/ent/user"

	_ "github.com/mattn/go-sqlite3"
)

func Example_m2m2Types() {
	client, err := ent.Open("sqlite3", "file:ent?mode=memory&cache=shared&_fk=1")
	if err != nil {
		log.Fatalf("failed opening connection to sqlite: %v", err)
	}
	defer client.Close()
	ctx := context.Background()
	// Run the auto migration tool.
	if err := client.Schema.Create(ctx); err != nil {
		log.Fatalf("failed creating schema resources: %v", err)
	}
	if err := Do(ctx, client); err != nil {
		log.Fatal(err)
	}
	// Output:
	// [Group(id=1, name=GitHub) Group(id=2, name=GitLab)]
	// [Group(id=1, name=GitHub)]
	// [User(id=1, age=30, name=a8m) User(id=2, age=28, name=nati)]
}

func Do(ctx context.Context, client *ent.Client) error {
	// Unlike `Save`, `SaveX` panics if an error occurs.
	hub := client.Group.
		Create().
		With(group.Field.Name.Set("GitHub")).
		SaveX(ctx)
	lab := client.Group.
		Create().
		With(group.Field.Name.Set("GitLab")).
		SaveX(ctx)
	a8m := client.User.
		Create().
		With(
			user.Field.Age.Set(30),
			user.Field.Name.Set("a8m"),
			user.Edge.Groups.AddIDs(hub.ID, lab.ID),
		).
		SaveX(ctx)
	nati := client.User.
		Create().
		With(user.Field.Age.Set(28), user.Field.Name.Set("nati"), user.Edge.Groups.AddIDs(hub.ID)).
		SaveX(ctx)

	// Query the edges.
	groups, err := ent.QueryUserGroups(client.User, a8m).
		All(ctx)
	if err != nil {
		return fmt.Errorf("querying a8m groups: %w", err)
	}
	slices.SortStableFunc(groups, func(i, j *ent.Group) int {
		return i.ID - j.ID
	})
	fmt.Println(groups)
	// Output: [Group(id=1, name=GitHub) Group(id=2, name=GitLab)]

	groups, err = ent.QueryUserGroups(client.User, nati).
		All(ctx)
	if err != nil {
		return fmt.Errorf("querying nati groups: %w", err)
	}
	fmt.Println(groups)
	// Output: [Group(id=1, name=GitHub)]

	// Traverse the graph.
	// [hub, lab] => [lab]
	labs := ent.QueryUserGroups(client.User, a8m).
		Where(group.Not(group.Edge.Users.HasWith(user.Field.Name.EQ("nati"))))
	// [a8m]
	members := ent.QueryGroupUsersFromQuery(labs)
	// [hub, lab]
	joined := ent.QueryUserGroupsFromQuery(members)
	// [a8m, nati]
	users, err := ent.QueryGroupUsersFromQuery(joined).
		All(ctx)
	if err != nil {
		return fmt.Errorf("traversing the graph: %w", err)
	}
	slices.SortStableFunc(users, func(i, j *ent.User) int {
		return i.ID - j.ID
	})
	fmt.Println(users)
	// Output: [User(id=1, age=30, name=a8m) User(id=2, age=28, name=nati)]
	return nil
}
