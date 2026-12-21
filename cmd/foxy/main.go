// Comando foxy inicia o bot do Discord.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"foxy/internal/bot"
	"foxy/internal/commands"
	"foxy/internal/config"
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

	b, err := bot.New(cfg, commands.All(), log)
	if err != nil {
		return err
	}
	if err := b.Start(); err != nil {
		return err
	}
	defer b.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Info("bot rodando, Ctrl+C para sair")
	<-ctx.Done()
	log.Info("desligando")
	return nil
}
