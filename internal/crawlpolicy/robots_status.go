package crawlpolicy

// RobotsStatus models only HTTP availability decisions. A 200 response still
// requires parsing and evaluation of the robots rules before page admission.
type RobotsDecision uint8
const (
 RobotsPause RobotsDecision = iota
 RobotsParse
 RobotsAbsent
)
func RobotsHTTP(status int) RobotsDecision {
 switch status {
 case 200:return RobotsParse
 case 404,410:return RobotsAbsent
 default:return RobotsPause
 }
}
