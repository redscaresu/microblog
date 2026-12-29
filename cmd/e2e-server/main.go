package main

import (
	"log"
	"microblog/pkg/cache"
	"microblog/pkg/handlers"
	"microblog/pkg/models"
	"microblog/pkg/repository"
	"sync"
)

func main() {
	postStore := &repository.MemoryPostStore{BlogPosts: []*models.BlogPost{}}
	postCache := cache.New([]*models.BlogPost{}, &sync.Mutex{})
	app := handlers.NewApplication("foo", "foo", postStore, postCache)

	log.Fatal(handlers.NewServer(":18080", app).ListenAndServe())
}
