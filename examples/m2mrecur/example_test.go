// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package main

import (
	"context"
	"fmt"
	"log"

	"entgo.io/ent/examples/m2mrecur/ent/user"

	"entgo.io/ent/examples/m2mrecur/ent"

	_ "github.com/mattn/go-sqlite3"
)

func Example_m2mRecur() {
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
	// [User(id=2, age=28, name=nati)]
	// []
	// []
	// [User(id=1, age=30, name=a8m)]
	// [28]
	// [a8m]
}

func Do(ctx context.Context, client *ent.Client) error {
	// Unlike `Save`, `SaveX` panics if an error occurs.
	a8m := client.User.
		Create().
		With(user.Field.Age.Set(30), user.Field.Name.Set("a8m")).
		SaveX(ctx)
	nati := client.User.
		Create().
		With(user.Field.Age.Set(28), user.Field.Name.Set("nati"), user.Edge.Followers.AddIDs(a8m.ID)).
		SaveX(ctx)

	// Query following/followers:

	flw := ent.QueryUserFollowing(client.User, a8m).AllX(ctx)
	fmt.Println(flw)
	// Output: [User(id=2, age=28, name=nati)]

	flr := ent.QueryUserFollowers(client.User, a8m).AllX(ctx)
	fmt.Println(flr)
	// Output: []

	flw = ent.QueryUserFollowing(client.User, nati).AllX(ctx)
	fmt.Println(flw)
	// Output: []

	flr = ent.QueryUserFollowers(client.User, nati).AllX(ctx)
	fmt.Println(flr)
	// Output: [User(id=1, age=30, name=a8m)]

	// Traverse the graph:

	followers := ent.QueryUserFollowers(client.User, nati)  // [a8m]
	following := ent.QueryUserFollowingFromQuery(followers) // [nati]
	ages := following.
		GroupBy(user.FieldAge). // [28]
		IntsX(ctx)
	fmt.Println(ages)
	// Output: [28]

	names := client.User.
		Query().
		Where(user.Not(user.Edge.Followers.Has())).
		GroupBy(user.FieldName).
		StringsX(ctx)
	fmt.Println(names)
	// Output: [a8m]
	return nil
}
