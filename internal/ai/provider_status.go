package ai
import("errors";"fmt";"context")
type ProviderStatusError struct{Status int; PreflightRejected bool; NoCharge bool}
var ErrChatNotSent=errors.New("chat request not sent")
func(e *ProviderStatusError)Error()string{return fmt.Sprintf("Polza AI HTTP %d",e.Status)}
func SafeProviderReason(e error)string{
 var v *ProviderStatusError
 if errors.As(e,&v){switch v.Status{case 401,403:return "HTTP 401/403: проверьте API-ключ и разрешения";case 402:return "HTTP 402: недостаточно средств или лимит ключа";case 404:return "HTTP 404: модель или API-метод недоступны";case 429:return "HTTP 429: ограничение частоты запросов";default:return fmt.Sprintf("HTTP %d: ошибка поставщика",v.Status)}}
 if errors.Is(e,context.DeadlineExceeded){return "превышено время ожидания API"}
 return "сетевой сбой, неверный ключ/модель или неподдерживаемый ответ API"
}
