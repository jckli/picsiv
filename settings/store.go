package settings

import (
	"context"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Platforms struct {
	Pixiv     bool `bson:"pixiv"`
	Twitter   bool `bson:"twitter"`
	Instagram bool `bson:"instagram"`
	TikTok    bool `bson:"tiktok"`
}

// Picsiv runs one replica. Load preferences once so messages never wait on MongoDB.
type Store struct {
	collection *mongo.Collection
	guilds     sync.Map
	writes     sync.Mutex
}

func Open(uri string) (*Store, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	s := &Store{collection: client.Database("sage").Collection("cypher")}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.load(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) load(ctx context.Context) error {
	cursor, err := s.collection.Find(ctx, bson.M{"picsiv": bson.M{"$type": "object"}}, options.Find().SetProjection(bson.M{"picsiv": 1}))
	if err != nil {
		return err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var doc struct {
			ID     string    `bson:"_id"`
			Picsiv Platforms `bson:"picsiv"`
		}
		doc.Picsiv.Pixiv = true
		if err := cursor.Decode(&doc); err != nil {
			return err
		}
		s.guilds.Store(doc.ID, doc.Picsiv)
	}
	return cursor.Err()
}

func (s *Store) Close() { s.collection.Database().Client().Disconnect(context.Background()) }

func (s *Store) Get(id string) Platforms {
	if s != nil {
		if v, ok := s.guilds.Load(id); ok {
			return v.(Platforms)
		}
	}
	return Platforms{Pixiv: true}
}

func (s *Store) Save(id string, change func(*Platforms)) (Platforms, error) {
	s.writes.Lock()
	defer s.writes.Unlock()
	p := s.Get(id)
	change(&p)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := s.collection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"picsiv": p}}, options.UpdateOne().SetUpsert(true))
	if err == nil {
		s.guilds.Store(id, p)
	}
	return p, err
}

func (s *Store) Remove(id string) error {
	s.writes.Lock()
	defer s.writes.Unlock()
	s.guilds.Delete(id)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := s.collection.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$unset": bson.M{"picsiv": ""}})
	if err != nil || result.ModifiedCount == 0 {
		return err
	}

	// Check at deletion time so a concurrent write by another bot is preserved.
	_, err = s.collection.DeleteOne(ctx, bson.M{
		"_id":   id,
		"$expr": bson.M{"$eq": bson.A{bson.M{"$size": bson.M{"$objectToArray": "$$ROOT"}}, 1}},
	})
	return err
}
