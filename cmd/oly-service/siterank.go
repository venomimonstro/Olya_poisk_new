package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/runtimecfg"
	"github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
	"github.com/venomimonstro/Olya_poisk_new/internal/siterank"
)

// This is an explicit offline diagnostic, not a resident service or publisher.
func runSiteRank(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("siterank", flag.ContinueOnError)
	file := fs.String("dsn-file", "", "absolute private PostgreSQL credential file")
	profile := fs.Bool("profile", false, "emit a reviewable rank profile instead of the diagnostic")
	output := fs.String("output", "", "optional absolute profile destination")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *file == "" || *output != "" && !*profile {
		return errors.New("absolute -dsn-file required")
	}
	dsn, err := runtimecfg.ReadSecret(*file)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := runtimecfg.OpenDB(ctx, dsn, "oly_siterank", true)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	snapshot, err := siterank.LoadSnapshot(ctx, db)
	if errors.Is(err, siterank.ErrSnapshotCapacity) {
		return err
	}
	if err != nil {
		return errors.New("SiteRank snapshot unavailable; inspect protected diagnostics")
	}
	report, err := siterank.Evaluate(ctx, snapshot)
	if err != nil {
		return errors.New("SiteRank calculation incomplete")
	}
	if *profile {
		doc, err := siterank.RankingDocument(report)
		if err != nil {
			return errors.New("SiteRank profile validation failed")
		}
		if *output != "" {
			if err := rankprofile.Install(*output, doc); err != nil {
				return errors.New("SiteRank profile installation failed")
			}
			return nil
		}
		return json.NewEncoder(os.Stdout).Encode(doc)
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Schema     int                 `json:"schema"`
		Diagnostic siterank.Diagnostic `json:"diagnostic"`
		Published  bool                `json:"published"`
	}{Schema: 2, Diagnostic: report, Published: false})
}
