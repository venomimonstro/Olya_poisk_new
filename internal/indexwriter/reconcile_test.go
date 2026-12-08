package indexwriter

import (
 "context"
 "errors"
 "strings"
 "testing"
)

type reconcileFixture struct{rows []ReconcileCandidate;changed bool;loads,checks int}
func(f *reconcileFixture)ReconcileCandidates(context.Context,int64,int)([]ReconcileCandidate,error){return f.rows,nil}
func(f *reconcileFixture)ReloadPublished(_ context.Context,r ReconcileCandidate)(Record,error){f.loads++;if f.changed{return Record{},ErrReconcileChanged};return Record{RevisionID:r.RevisionID,DocumentID:r.DocumentID,Digest:r.Digest},nil}
func(f *reconcileFixture)Obsolete(context.Context,ReconcileCandidate)(bool,error){f.checks++;return !f.changed,nil}
type reconcileMock struct{states map[int64]IndexState;writes,deletes int;fail int64}
func(m *reconcileMock)Inspect(_ context.Context,id int64)(IndexState,error){if id==m.fail{return IndexState{},errors.New("offline")};return m.states[id],nil}
func(m *reconcileMock)WriteVerified(context.Context,Record)error{m.writes++;return nil}
func(m *reconcileMock)DeleteVerified(context.Context,int64)error{m.deletes++;return nil}
func TestReconcileModes(t *testing.T){
 digest:=strings.Repeat("a",64)
 for _,tc:=range []struct{apply,changed bool;writes,deletes,skips int}{{false,false,0,0,0},{true,false,2,1,0},{true,true,0,0,3}}{
  f:=&reconcileFixture{rows:[]ReconcileCandidate{{1,10,digest,true},{2,11,digest,true},{3,12,digest,false},{4,13,digest,true}},changed:tc.changed}
  m:=&reconcileMock{states:map[int64]IndexState{2:{true,11,strings.Repeat("b",64),1},3:{true,12,digest,1},4:{true,13,digest,1}}}
  r,e:=ReconcilePage(context.Background(),f,m,0,4,tc.apply)
  if e!=nil||r.Checked!=4||r.LastRevision!=4||r.Missing!=1||r.Mismatched!=1||r.ObsoletePresent!=1||r.Repaired!=tc.writes||r.Removed!=tc.deletes||r.Changed!=tc.skips||m.writes!=tc.writes||m.deletes!=tc.deletes{t.Fatal(tc,r,e)}
  if r.PublishedChecked!=3||r.PublishedMatched!=1||r.ObsoleteChecked!=1{t.Fatal("classification",r)}
  if !tc.apply&&(f.loads!=0||f.checks!=0){t.Fatal("audit mutated")}
 }
}
func TestReconcileCursorAndValidation(t *testing.T){
 digest:=strings.Repeat("a",64);f:=&reconcileFixture{rows:[]ReconcileCandidate{{1,10,digest,true},{2,11,digest,true}}}
 m:=&reconcileMock{fail:2}
 r,e:=ReconcilePage(context.Background(),f,m,0,2,true);if e==nil||r.LastRevision!=1||r.Checked!=1||m.writes!=1{t.Fatal(r,e)}
 f.rows[1].RevisionID=1;m.writes=0
 r,e=ReconcilePage(context.Background(),f,m,0,2,true);if e==nil||r.LastRevision!=0||m.writes!=0{t.Fatal("invalid page caused write",r,e)}
}

type failingMutation struct{reconcileMock}
func(m *failingMutation)WriteVerified(context.Context,Record)error{return errors.New("write verification failed")}
func(m *failingMutation)DeleteVerified(context.Context,int64)error{return errors.New("delete verification failed")}
func TestReconcileIncompleteMutationCounts(t *testing.T){
 digest:=strings.Repeat("a",64)
 for _,published:=range []bool{true,false}{
  f:=&reconcileFixture{rows:[]ReconcileCandidate{{1,10,digest,true},{2,11,digest,published}}}
  m:=&failingMutation{reconcileMock:reconcileMock{states:map[int64]IndexState{1:{true,10,digest,1},2:{true,11,digest,0}}}}
  r,e:=ReconcilePage(context.Background(),f,m,0,2,true)
  if e==nil||r.LastRevision!=1||r.Checked!=1||r.PublishedChecked!=1||r.PublishedMatched!=1||r.ObsoleteChecked!=0||r.Missing!=0||r.Mismatched!=0||r.ObsoletePresent!=0||r.Repaired!=0||r.Removed!=0{t.Fatal(published,r,e)}
 }
}
