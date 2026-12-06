package publication

import (
 "context"
 "database/sql"
 "errors"
)

// PostgresSource uses a caller-owned database/sql pool with read-only grants.
// The production driver and connection configuration are supplied by deployment.
type PostgresSource struct{ DB *sql.DB }
func(p PostgresSource) begin(ctx context.Context)(*sql.Tx,int64,error){
 if p.DB==nil{return nil,0,errors.New("missing database pool")}
 tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true});if err!=nil{return nil,0,err}
 var head int64
 if err=tx.QueryRowContext(ctx,"SELECT version FROM corpus.publication_clock WHERE singleton").Scan(&head);err!=nil{tx.Rollback();return nil,0,err}
 return tx,head,nil
}
func(p PostgresSource) Snapshot(ctx context.Context,limit int)(int64,map[int64]int64,error){
 if limit<1||limit>3000000{return 0,nil,errors.New("invalid snapshot limit")}
 tx,head,err:=p.begin(ctx);if err!=nil{return 0,nil,err};defer tx.Rollback()
 rows,err:=tx.QueryContext(ctx,`SELECT d.id,d.published_revision_id FROM corpus.documents d JOIN crawl.origins o ON o.id=d.origin_id JOIN corpus.revisions r ON r.id=d.published_revision_id AND r.document_id=d.id WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version ORDER BY d.id LIMIT $1`,limit+1)
 if err!=nil{return 0,nil,err};defer rows.Close()
 entries:=make(map[int64]int64)
 for rows.Next(){var id,rev int64;if err=rows.Scan(&id,&rev);err!=nil{return 0,nil,err};if len(entries)>=limit{return 0,nil,errors.New("snapshot capacity exceeded")};entries[id]=rev}
 if err=rows.Err();err!=nil{return 0,nil,err};if err=rows.Close();err!=nil{return 0,nil,err};if err=tx.Commit();err!=nil{return 0,nil,err}
 return head,entries,nil
}
func(p PostgresSource) Events(ctx context.Context,after int64,limit int)(int64,[]Event,error){
 if after<0||limit<1||limit>BatchLimit{return 0,nil,errors.New("invalid event cursor")}
 tx,head,err:=p.begin(ctx);if err!=nil{return 0,nil,err};defer tx.Rollback()
 // Avoid pulling pages of events if a complete snapshot is cheaper/required.
 if head<after||head-after>int64(limit){if err=tx.Commit();err!=nil{return 0,nil,err};return head,nil,nil}
 rows,err:=tx.QueryContext(ctx,"SELECT version,document_id,coalesce(revision_id,0) FROM corpus.publication_events WHERE version>$1 AND version<=$2 ORDER BY version LIMIT $3",after,head,limit)
 if err!=nil{return 0,nil,err};defer rows.Close()
 events:=make([]Event,0,limit)
 for rows.Next(){var e Event;if err=rows.Scan(&e.Version,&e.DocumentID,&e.RevisionID);err!=nil{return 0,nil,err};events=append(events,e)}
 if err=rows.Err();err!=nil{return 0,nil,err};if err=rows.Close();err!=nil{return 0,nil,err};if err=tx.Commit();err!=nil{return 0,nil,err};return head,events,nil
}
