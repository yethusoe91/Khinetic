package main

import (
	"context"
	"log"
	"os"
	"time"
)

func watchParent(ctx context.Context, pid int, every time.Duration, gone func()) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if os.Getppid() != pid {
				log.Printf("desktop app %d exited, stopping", pid)
				gone()
				return
			}
		}
	}
}
