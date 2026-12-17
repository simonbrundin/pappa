package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"mailagent/ai"
	"mailagent/config"
	"mailagent/links"
	"mailagent/mcp"
	"mailagent/rules"
)

var (
	addr       = flag.String("addr", ":8401", "HTTP address")
	configPath = flag.String("config", "config/config.yaml", "Path to configuration file")
	rulesPath  = flag.String("rules", "rules.md", "Path to rules markdown file")
	// rulesDefault är den regelfil som bakades in i imagen. Den används
	// för att fylla en tom volym första gången containern startar, så att
	// en redigerad regel inte försvinner när containern startas om.
	rulesDefault = flag.String("rules-default", "", "Path to a default rules file, used when the rules file does not exist yet")
	// statePath är filen där köer, analyser, feedback, beslut och pågående
	// inloggningar sparas mellan omstarter. Tom sträng = bara i minnet.
	statePath = flag.String("state", "state.json", "Path to the persistent state file (empty = memory only)")
)

func main() {
	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		cancel()
	}()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	if *rulesDefault != "" {
		if err := rules.SeedFile(*rulesPath, *rulesDefault); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to seed rules file: %v\n", err)
		}
	}

	ruleContent, err := os.ReadFile(*rulesPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read rules: %v\n", err)
		os.Exit(1)
	}

	ruleSet, err := rules.ParseMarkdown(string(ruleContent))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to parse rules: %v\n", err)
		os.Exit(1)
	}

	apiKey, _ := cfg.GetAPIKey()
	aiProvider := ai.NewOpenAIProvider(&cfg.AI, apiKey)

	// Länkhämtaren startar en headless-browser först när den behövs.
	linkFetcher := links.New(cfg.Links)
	defer linkFetcher.Close()

	log.Printf("Starting mailagent on %s", *addr)

	server := mcp.NewServer(cfg, aiProvider, ruleSet, *rulesPath, string(ruleContent))
	if err := server.OpenState(*statePath); err != nil {
		log.Fatalf("Failed to load state: %v", err)
	}
	server.SetLinkFetcher(linkFetcher)
	if err := server.StartHTTP(ctx, *addr); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}
