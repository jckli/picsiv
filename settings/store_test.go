package settings

import (
	"os"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestStoreReload(t *testing.T) {
	uri := os.Getenv("PICSIV_TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("requires a disposable test database")
	}
	s, err := Open(uri)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.collection.InsertOne(t.Context(), bson.M{"_id": "1", "other": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save("3", func(p *Platforms) { p.Pixiv = false; p.Gallery = false; p.HideOriginal = false }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.collection.InsertOne(t.Context(), bson.M{"_id": "4", "picsiv": bson.M{"twitter": true, "pixiv": false}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Save("1", func(p *Platforms) { p.Twitter = true })
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err = Open(uri)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Get("4") != (Platforms{Twitter: true, Gallery: true, HideOriginal: true}) {
		t.Fatal("existing server lost defaults")
	}
	filter := bson.M{"_id": "1", "picsiv.pixiv": true, "picsiv.twitter": true, "other": true, "twitter": bson.M{"$exists": false}}
	if err := s.collection.FindOne(t.Context(), filter).Err(); err != nil {
		t.Fatal(err)
	}
	if s.Get("1") != (Platforms{Pixiv: true, Twitter: true, Gallery: true, HideOriginal: true}) || s.Get("2") != (Platforms{Pixiv: true, Gallery: true, HideOriginal: true}) || s.Get("3").Pixiv || s.Get("3").Gallery || s.Get("3").HideOriginal {
		t.Fatal("incorrect settings after reconnect")
	}

	for _, id := range []string{"1", "3", "3"} {
		if err := s.Remove(id); err != nil {
			t.Fatal(err)
		}
		if s.Get(id) != (Platforms{Pixiv: true, Gallery: true, HideOriginal: true}) {
			t.Fatal("cached settings survived removal")
		}
	}
	shared := bson.M{"_id": "1", "other": true, "picsiv": bson.M{"$exists": false}}
	if err := s.collection.FindOne(t.Context(), shared).Err(); err != nil {
		t.Fatal(err)
	}
	if err := s.collection.FindOne(t.Context(), bson.M{"_id": "3"}).Err(); err != mongo.ErrNoDocuments {
		t.Fatalf("expected empty document to be removed, got %v", err)
	}
}
