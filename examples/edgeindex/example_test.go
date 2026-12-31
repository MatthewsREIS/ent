// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package main

import (
	"context"
	"fmt"
	"log"

	"entgo.io/ent/examples/edgeindex/ent"
	"entgo.io/ent/examples/edgeindex/ent/city"
	"entgo.io/ent/examples/edgeindex/ent/street"

	_ "github.com/mattn/go-sqlite3"
)

func Example_edgeIndex() {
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
}

func Do(ctx context.Context, client *ent.Client) error {
	// Unlike `Save`, `SaveX` panics if an error occurs.
	tlv := client.City.
		Create().
		With(city.Field.Name.Set("TLV")).
		SaveX(ctx)
	nyc := client.City.
		Create().
		With(city.Field.Name.Set("NYC")).
		SaveX(ctx)
	// Add a street "ST" to "TLV".
	client.Street.
		Create().
		With(street.Field.Name.Set("ST"), street.Edge.City.SetID(tlv.ID)).
		SaveX(ctx)
	// This operation fails because "ST"
	// was already created under "TLV".
	if err := client.Street.
		Create().
		With(street.Field.Name.Set("ST"), street.Edge.City.SetID(tlv.ID)).
		Exec(ctx); err == nil {
		return fmt.Errorf("expecting creation to fail")
	}
	// Add a street "ST" to "NYC".
	client.Street.
		Create().
		With(street.Field.Name.Set("ST"), street.Edge.City.SetID(nyc.ID)).
		SaveX(ctx)
	return nil
}
