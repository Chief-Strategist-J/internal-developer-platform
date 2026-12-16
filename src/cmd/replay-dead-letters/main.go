/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEAD-LETTER REPLAY ROLE (L-02, D-06)

 1. Role:
    - Loads configuration and republishes dead-lettered events to their original subjects.
 2. Invariants:
    - Operator-run; consumers deduplicate, so a repeated replay applies nothing twice.
    - Zero inline comments below this header.
*/
package main

import (
	"context"
	"log"
	"time"

	"internal-developer-platform/src/app"
	"internal-developer-platform/src/infra/config"
)

const replayTimeout = time.Minute

func main() {
	cfg, err := config.LoadConfig("config/default.yaml")
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), replayTimeout)
	defer cancel()
	replayed, err := app.ReplayDeadLetters(ctx, cfg.Messaging)
	log.Printf("replayed %d dead letters", replayed)
	if err != nil {
		log.Fatalf("replay stopped: %v", err)
	}
}
