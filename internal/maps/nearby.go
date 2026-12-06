package maps

import(
 "context"
 "database/sql"
 "errors"
 "math"
 "regexp"
 "strings"
 "unicode"
 "unicode/utf8"
)
var ErrInvalid=errors.New("invalid geographic search")
var slug=regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
type Filter struct{
 Latitude,Longitude float64
 RadiusMeters int
 Query,Category string
 Limit int
}
type Place struct{
 ID,OrganizationID int64
 Name,Website,Category,Region,Address,Source,ObservedAt string
 Latitude,Longitude,DistanceMeters float64
}
func(f Filter) Valid()bool{
 if math.IsNaN(f.Latitude)||math.IsNaN(f.Longitude)||math.IsInf(f.Latitude,0)||math.IsInf(f.Longitude,0)||f.Latitude< -90||f.Latitude>90||f.Longitude< -180||f.Longitude>180||f.RadiusMeters<100||f.RadiusMeters>50000||f.Limit<1||f.Limit>50{return false}
 if len(f.Query)>256||!utf8.ValidString(f.Query)||strings.IndexFunc(f.Query,unicode.IsControl)>=0||f.Category!=""&&!slug.MatchString(f.Category){return false}
 return f.Category!=""||strings.TrimSpace(f.Query)!=""
}
type Searcher struct{DB *sql.DB}
// Nearby uses PostGIS geography, a bounded radius, and approved source view.
// Distances are geographic distances, not driving distances or travel times.
func(s Searcher) Nearby(ctx context.Context,f Filter)([]Place,error){
 if !f.Valid(){return nil,ErrInvalid};if s.DB==nil{return nil,errors.New("maps unavailable")}
 rows,e:=s.DB.QueryContext(ctx,`WITH point AS (SELECT geo.ST_SetSRID(geo.ST_MakePoint($1::double precision,$2::double precision),4326)::geo.geography AS pos)
 SELECT p.id,p.organization_id,p.name,p.website,p.category,p.region,p.address,p.source,
 to_char(p.observed_at AT TIME ZONE 'UTC','YYYY-MM-DD'),p.latitude,p.longitude,
 geo.ST_Distance(p.location,point.pos) AS distance
 FROM geo.visible_places p CROSS JOIN point
 WHERE geo.ST_DWithin(p.location,point.pos,$3::double precision)
 AND ($4='' OR p.search_vector @@ plainto_tsquery('russian'::regconfig,$4))
 AND ($5='' OR p.category=$5)
 ORDER BY distance,p.id LIMIT $6`,f.Longitude,f.Latitude,f.RadiusMeters,strings.TrimSpace(f.Query),f.Category,f.Limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Place,0,f.Limit)
 for rows.Next(){var p Place;if e=rows.Scan(&p.ID,&p.OrganizationID,&p.Name,&p.Website,&p.Category,&p.Region,&p.Address,&p.Source,&p.ObservedAt,&p.Latitude,&p.Longitude,&p.DistanceMeters);e!=nil{return nil,e};out=append(out,p)}
 if e=rows.Err();e!=nil{return nil,e};return out,nil
}
