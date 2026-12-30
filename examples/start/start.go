// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"entgo.io/ent/examples/start/ent"
	"entgo.io/ent/examples/start/ent/car"
	"entgo.io/ent/examples/start/ent/group"
	"entgo.io/ent/examples/start/ent/user"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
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
	if _, err = CreateUser(ctx, client); err != nil {
		log.Fatal(err)
	}
	if _, err = QueryUser(ctx, client); err != nil {
		log.Fatal(err)
	}
	a8m, err := CreateCars(ctx, client)
	if err != nil {
		log.Fatal(err)
	}
	if err := QueryCars(ctx, client, a8m); err != nil {
		log.Fatal(err)
	}
	if err := QueryCarUsers(ctx, client, a8m); err != nil {
		log.Fatal(err)
	}
	if err := CreateGraph(ctx, client); err != nil {
		log.Fatal(err)
	}
	if err := QueryGithub(ctx, client); err != nil {
		log.Fatal(err)
	}
	if err := QueryArielCars(ctx, client); err != nil {
		log.Fatal(err)
	}
	if err := QueryGroupWithUsers(ctx, client); err != nil {
		log.Fatal(err)
	}
}

func CreateUser(ctx context.Context, client *ent.Client) (*ent.User, error) {
	u, err := client.User.
		Create().
		With(user.Field.Age.Set(30), user.Field.Name.Set("a8m")).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed creating user: %w", err)
	}
	log.Println("user was created: ", u)
	return u, nil
}

func QueryUser(ctx context.Context, client *ent.Client) (*ent.User, error) {
	u, err := client.User.
		Query().
		Where(user.Field.Name.EQ("a8m")).
		// `Only` fails if no user found,
		// or more than 1 user returned.
		Only(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed querying user: %w", err)
	}
	log.Println("user returned: ", u)
	return u, nil
}

func CreateCars(ctx context.Context, client *ent.Client) (*ent.User, error) {
	// Create a new car with model "Tesla".
	tesla, err := client.Car.
		Create().
		With(car.Field.Model.Set("Tesla"), car.Field.RegisteredAt.Set(time.Now())).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed creating car: %w", err)
	}

	// Create a new car with model "Ford".
	ford, err := client.Car.
		Create().
		With(car.Field.Model.Set("Ford"), car.Field.RegisteredAt.Set(time.Now())).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed creating car: %w", err)
	}
	log.Println("car was created: ", ford)

	// Create a new user, and add it the 2 cars.
	a8m, err := client.User.
		Create().
		With(
			user.Field.Age.Set(30),
			user.Field.Name.Set("a8m"),
			user.Edge.Cars.AddIDs(tesla.ID, ford.ID),
		).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed creating user: %w", err)
	}
	log.Println("user was created: ", a8m)
	return a8m, nil
}

func QueryCars(ctx context.Context, client *ent.Client, a8m *ent.User) error {
	cars, err := ent.QueryUserCars(client.User, a8m).All(ctx)
	if err != nil {
		return fmt.Errorf("failed querying user cars: %w", err)
	}
	log.Println("returned cars:", cars)

	// What about filtering specific cars.
	ford, err := ent.QueryUserCars(client.User, a8m).
		Where(car.Field.Model.EQ("Ford")).
		Only(ctx)
	if err != nil {
		return fmt.Errorf("failed querying user cars: %w", err)
	}
	log.Println(ford)
	return nil
}

func QueryCarUsers(ctx context.Context, client *ent.Client, a8m *ent.User) error {
	cars, err := ent.QueryUserCars(client.User, a8m).All(ctx)
	if err != nil {
		return fmt.Errorf("failed querying user cars: %w", err)
	}

	// Query the inverse edge.
	for _, c := range cars {
		owner, err := ent.QueryCarOwner(client.Car, c).Only(ctx)
		if err != nil {
			return fmt.Errorf("failed querying car %q owner: %w", c.Model, err)
		}
		log.Printf("car %q owner: %q\n", c.Model, owner.Name)
	}
	return nil
}

func CreateGraph(ctx context.Context, client *ent.Client) error {
	// First, create the users.
	a8m, err := client.User.
		Create().
		With(user.Field.Age.Set(30), user.Field.Name.Set("Ariel")).
		Save(ctx)
	if err != nil {
		return err
	}
	neta, err := client.User.
		Create().
		With(user.Field.Age.Set(28), user.Field.Name.Set("Neta")).
		Save(ctx)
	if err != nil {
		return err
	}
	// Then, create the cars, and attach them to the users created above.
	err = client.Car.
		Create().
		With(
			car.Field.Model.Set("Tesla"),
			car.Field.RegisteredAt.Set(time.Now()),
			// Attach this car to Ariel.
			car.Edge.Owner.SetID(a8m.ID),
		).
		Exec(ctx)
	if err != nil {
		return err
	}
	err = client.Car.
		Create().
		With(
			car.Field.Model.Set("Mazda"),
			car.Field.RegisteredAt.Set(time.Now()),
			// Attach this car to Ariel.
			car.Edge.Owner.SetID(a8m.ID),
		).
		Exec(ctx)
	if err != nil {
		return err
	}
	err = client.Car.
		Create().
		With(
			car.Field.Model.Set("Ford"),
			car.Field.RegisteredAt.Set(time.Now()),
			// Attach this car to Neta.
			car.Edge.Owner.SetID(neta.ID),
		).
		Exec(ctx)
	if err != nil {
		return err
	}
	// Create the groups, and add their users in the creation.
	err = client.Group.
		Create().
		With(group.Field.Name.Set("GitLab"), group.Edge.Users.AddIDs(neta.ID, a8m.ID)).
		Exec(ctx)
	if err != nil {
		return err
	}
	err = client.Group.
		Create().
		With(group.Field.Name.Set("GitHub"), group.Edge.Users.AddIDs(a8m.ID)).
		Exec(ctx)
	if err != nil {
		return err
	}
	log.Println("The graph was created successfully")
	return nil
}

func QueryGithub(ctx context.Context, client *ent.Client) error {
	// (Group(Name=GitHub),)
	groups := client.Group.
		Query().
		Where(group.Field.Name.EQ("GitHub"))
	// (User(Name=Ariel, Age=30),)
	users := ent.QueryGroupUsersFromQuery(groups)
	// (Car(Model=Tesla, RegisteredAt=<Time>), Car(Model=Mazda, RegisteredAt=<Time>),)
	cars, err := ent.QueryUserCarsFromQuery(users).
		All(ctx)
	if err != nil {
		return fmt.Errorf("failed getting cars: %w", err)
	}
	log.Println("cars returned:", cars)
	// Output: (Car(Model=Tesla, RegisteredAt=<Time>), Car(Model=Mazda, RegisteredAt=<Time>),)
	return nil
}

func QueryArielCars(ctx context.Context, client *ent.Client) error {
	// Get "Ariel" from previous steps.
	a8m := client.User.
		Query().
		Where(user.Edge.Cars.Has(), user.Field.Name.EQ("Ariel")).
		OnlyX(ctx)
	// Get the groups, that a8m is connected to:
	// (Group(Name=GitHub), Group(Name=GitLab),)
	groups := ent.QueryUserGroups(client.User, a8m)
	// (User(Name=Ariel, Age=30), User(Name=Neta, Age=28),)
	users := ent.QueryGroupUsersFromQuery(groups)
	// Get Neta and Ariel cars, but filter out those who named "Mazda".
	cars, err := ent.QueryUserCarsFromQuery(users).
		Where(car.Not(car.Field.Model.EQ("Mazda"))).
		All(ctx)
	if err != nil {
		return fmt.Errorf("failed getting cars: %w", err)
	}
	log.Println("cars returned:", cars)
	return nil
}

func QueryGroupWithUsers(ctx context.Context, client *ent.Client) error {
	groups, err := client.Group.
		Query().
		Where(group.Edge.Users.Has()).
		All(ctx)
	if err != nil {
		return fmt.Errorf("failed getting groups: %w", err)
	}
	log.Println("groups returned:", groups)
	// Output: (Group(Name=GitHub), Group(Name=GitLab),)
	return nil
}
