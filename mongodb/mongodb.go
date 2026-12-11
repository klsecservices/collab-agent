package mongodb

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func HandleMongoError(err error, client *mongo.Client) {
	if err == nil {
		return
	}

	if strings.Contains(err.Error(), "client is disconnected") {
		fmt.Println("MongoDB connection error detected, attempting to reconnect...")

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		opts := options.Client().ApplyURI("mongodb://db:27017/")
		newClient, err := mongo.Connect(ctx, opts)
		if err != nil {
			fmt.Printf("Failed to reconnect to MongoDB: %v\n", err)
			os.Exit(1)
		}
		*client = *newClient

		fmt.Println("Successfully reconnected to MongoDB")
		return
	}

	fmt.Printf("MongoDB error: %v\n", err)
}

func ttlExpireAfterSeconds() int32 {
	raw := os.Getenv("REQUEST_TTL_DAYS")
	if raw == "" {
		return 0
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days <= 0 {
		return 0
	}
	return int32(days * 24 * 3600)
}

func createIndex(ctx context.Context, coll *mongo.Collection, model mongo.IndexModel) {
	_, err := coll.Indexes().CreateOne(ctx, model)
	if err != nil {
		fmt.Printf("index %s on %s: %v\n", coll.Name(), indexName(model), err)
		return
	}
}

func indexName(model mongo.IndexModel) string {
	if model.Options != nil && model.Options.Name != nil {
		return *model.Options.Name
	}
	return "(unnamed)"
}

func EnsureIndexes(client *mongo.Client) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	db := client.Database("collab2")
	fmt.Println("Ensuring MongoDB indexes...")

	createIndex(ctx, db.Collection("requests"), mongo.IndexModel{
		Keys:    bson.D{{Key: "host", Value: 1}, {Key: "timestamp", Value: -1}},
		Options: options.Index().SetName("host_timestamp"),
	})
	createIndex(ctx, db.Collection("requests"), mongo.IndexModel{
		Keys:    bson.D{{Key: "host", Value: 1}, {Key: "patternid", Value: 1}, {Key: "timestamp", Value: -1}},
		Options: options.Index().SetName("host_patternid_timestamp"),
	})
	createIndex(ctx, db.Collection("dns_requests"), mongo.IndexModel{
		Keys:    bson.D{{Key: "host", Value: 1}, {Key: "timestamp", Value: -1}},
		Options: options.Index().SetName("host_timestamp"),
	})
	createIndex(ctx, db.Collection("smtp_requests"), mongo.IndexModel{
		Keys:    bson.D{{Key: "host", Value: 1}, {Key: "timestamp", Value: -1}},
		Options: options.Index().SetName("host_timestamp"),
	})
	createIndex(ctx, db.Collection("domains"), mongo.IndexModel{
		Keys:    bson.D{{Key: "accesskey", Value: 1}},
		Options: options.Index().SetName("accesskey_unique").SetUnique(true),
	})
	createIndex(ctx, db.Collection("responses"), mongo.IndexModel{
		Keys:    bson.D{{Key: "host", Value: 1}},
		Options: options.Index().SetName("host"),
	})
	createIndex(ctx, db.Collection("dns_records"), mongo.IndexModel{
		Keys:    bson.D{{Key: "host", Value: 1}},
		Options: options.Index().SetName("host"),
	})
	createIndex(ctx, db.Collection("dns_records"), mongo.IndexModel{
		Keys:    bson.D{{Key: "host", Value: 1}, {Key: "name", Value: 1}, {Key: "type", Value: 1}},
		Options: options.Index().SetName("host_name_type"),
	})

	expire := ttlExpireAfterSeconds()
	if expire > 0 {
		for _, name := range []string{"requests", "dns_requests", "smtp_requests"} {
			createIndex(ctx, db.Collection(name), mongo.IndexModel{
				Keys:    bson.D{{Key: "timestamp", Value: 1}},
				Options: options.Index().SetName("timestamp_ttl").SetExpireAfterSeconds(expire),
			})
		}
		fmt.Printf("TTL indexes expireAfterSeconds=%d\n", expire)
	} else {
		for _, name := range []string{"requests", "dns_requests", "smtp_requests"} {
			_, err := db.Collection(name).Indexes().DropOne(ctx, "timestamp_ttl")
			if err != nil && !strings.Contains(err.Error(), "index not found") {
				fmt.Printf("drop timestamp_ttl on %s: %v\n", name, err)
			}
		}
		fmt.Println("TTL indexes disabled")
	}

	fmt.Println("MongoDB indexes ready")
}
