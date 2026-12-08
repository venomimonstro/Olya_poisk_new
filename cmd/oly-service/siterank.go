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
	writer := fs.String("writer-dsn-file","","optional dedicated diagnostic writer credential")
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
	if *writer!="" {
		secret,e:=runtimecfg.ReadSecret(*writer);if e!=nil{return e}
		w,e:=runtimecfg.OpenDB(ctx,secret,"oly_rank_writer",false);if e!=nil{return e};defer w.Close();w.SetMaxOpenConns(1)
		if e=siterank.SaveDiagnostic(ctx,w,report);e!=nil{return e}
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
	}{Schema: 3, Diagnostic: report, Published: false})
}

func runCoverage(ctx context.Context,args []string)error{
 fs:=flag.NewFlagSet("coverage",flag.ContinueOnError)
 file:=fs.String("dsn-file","","absolute private rank writer DSN")
 limit:=fs.Int("limit",100,"origins per batch")
 if e:=fs.Parse(args);e!=nil{return e};if fs.NArg()!=0||*limit<1||*limit>100{return errors.New("invalid coverage options")}
 secret,e:=runtimecfg.ReadSecret(*file);if e!=nil{return e}
 ctx,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel()
 db,e:=runtimecfg.OpenDB(ctx,secret,"oly_rank_writer",false);if e!=nil{return e};defer db.Close();db.SetMaxOpenConns(1)
 n,e:=siterank.CollectCoverage(ctx,db,*limit);if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(map[string]int{"collected":n})
}
