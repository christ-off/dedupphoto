package main

import (
	"context"
	"flag"
	"fmt"
	_ "image/jpeg" // registers the JPEG decoder used by image.Decode
	_ "image/png"  // registers the PNG decoder used by image.Decode
	"log"
	"time"

	_ "github.com/gen2brain/heic" // registers the HEIC decoder used by image.Decode (images.go adds a brand to it)
)

func parseFlags() Config {
	var config Config

	flag.StringVar(&config.Folder, "folder", "", "folder to find all images")
	flag.StringVar(&config.TrashBin, "trashbin", "", "when delete, we move duplicated images to the specified trash bin folder, or if empty we delete those")
	flag.BoolVar(&config.IsRecursive, "recursive", true, "whether find images in nested folders")
	flag.BoolVar(&config.DryRun, "dryrun", true, "print the dryrun message")

	flag.Parse()

	return config
}

func main() {
	config := parseFlags()

	if config.Folder == "" {
		log.Fatalf("input folder is empty!")
	}

	fmt.Printf("search in folder path: %s\n", config.Folder)
	if config.IsRecursive {
		fmt.Println("search in nested folders as well")
	}
	if config.TrashBin == "" {
		fmt.Println("deletion will actually delete the duplicated image")
	} else {
		fmt.Println("deletion will only move duplicated ones to", config.TrashBin)
	}

	if config.DryRun {
		fmt.Println("please run with --dryrun=false")
		return
	}

	lib, err := NewLibrary(config, readFingerprint)
	if err != nil {
		log.Fatalln("error:", err)
	}

	errChan := make(chan error, 2)
	go func() { errChan <- webServer(lib) }()
	go func() { errChan <- watchFolder(context.Background(), lib, 2*time.Second, nil) }()

	if err := lib.StartRescan(); err != nil {
		log.Fatalln("error:", err)
	}

	log.Fatalln("error:", <-errChan)
}
