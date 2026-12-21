// Comando foxy inicia o bot do Discord.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"foxy/internal/config"
	"foxy/internal/discordbot"
	"foxy/internal/discordbot/commands"
	"foxy/internal/ollamaagent"
	"foxy/internal/ollamaclient"
)

func main() {
	level := slog.LevelInfo
	if os.Getenv("DEBUG") != "" {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	if err := run(log); err != nil {
		log.Error("encerrando com erro", "erro", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ai := ollamaagent.New(
		ollamaclient.New(cfg.OllamaURL, cfg.OllamaModel, cfg.OllamaThink),
		cfg.Skills.Prompt,
		1, // uma chamada ao modelo por vez: o Ollama local atende melhor assim
	)
	log.Info("IA configurada", "url", cfg.OllamaURL, "modelo", cfg.OllamaModel, "think", cfg.OllamaThink,
		"skills", cfg.Skills.Names)

	b, err := discordbot.New(cfg, commands.All(), ai, log)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := b.Start(ctx); err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		b.Close(closeCtx)
	}()

	log.Info("bot rodando, Ctrl+C para sair")
	<-ctx.Done()
	log.Info("desligando")
	return nil
}
