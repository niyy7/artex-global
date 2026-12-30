package main

import (
 "context"
 "crypto/aes"
 "crypto/cipher"
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "encoding/base64"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "log"
 "net"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "time"

 "github.com/golang-jwt/jwt/v5"
 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/pgxpool"
 "golang.org/x/crypto/bcrypt"
)

type ctxKey string
const uidKey ctxKey = "uid"

type app struct {
 db *pgxpool.Pool
 sessionKey []byte
 encKey [32]byte
 bootstrap string
 client *http.Client
}

type credentials struct { Username string `json:"username"`; Password string `json:"password"`; SetupToken string `json:"setup_token"` }
type settingsInput struct { Provider string `json:"provider"`; BaseURL string `json:"base_url"`; Model string `json:"model"`; APIKey string `json:"api_key"` }
type chatInput struct { Message string `json:"message"` }
type chatMessage struct { Role string `json:"role"`; Content string `json:"content"` }

func main() {
 dsn:=os.Getenv("DATABASE_URL"); secret:=os.Getenv("SESSION_SECRET"); enc:=os.Getenv("APP_ENCRYPTION_KEY"); bootstrap:=os.Getenv("BOOTSTRAP_TOKEN")
 if dsn=="" || len(secret)<32 || len(enc)<32 || len(bootstrap)<24 { log.Fatal("DATABASE_URL and secure application secrets are required") }
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second); defer cancel()
 db,err:=pgxpool.New(ctx,dsn); if err!=nil { log.Fatal("database configuration failed") }; defer db.Close()
 if err=db.Ping(ctx); err!=nil { log.Fatal("database connection failed") }
 schema:=`${tick}CREATE TABLE IF NOT EXISTS safe_chat_users(id BIGSERIAL PRIMARY KEY,username TEXT NOT NULL UNIQUE,password_hash TEXT NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
 CREATE TABLE IF NOT EXISTS safe_chat_settings(user_id BIGINT PRIMARY KEY REFERENCES safe_chat_users(id) ON DELETE CASCADE,provider TEXT NOT NULL DEFAULT 'openai-compatible',base_url TEXT NOT NULL DEFAULT 'https://api.openai.com/v1',model TEXT NOT NULL DEFAULT '',api_key_enc TEXT NOT NULL DEFAULT '',updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
 CREATE TABLE IF NOT EXISTS safe_chat_messages(id BIGSERIAL PRIMARY KEY,user_id BIGINT NOT NULL REFERENCES safe_chat_users(id) ON DELETE CASCADE,role TEXT NOT NULL CHECK(role IN ('user','assistant')),content TEXT NOT NULL,created_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
 CREATE INDEX IF NOT EXISTS safe_chat_messages_user_id_id_idx ON safe_chat_messages(user_id,id DESC);`${tick}
 if _,err=db.Exec(ctx,schema); err!=nil { log.Fatal("database schema setup failed") }
 a:=&app{db:db,sessionKey:[]byte(secret),encKey:sha256.Sum256([]byte(enc)),bootstrap:bootstrap,client:&http.Client{Timeout:75*time.Second}}
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /healthz",a.health)
 mux.HandleFunc("GET /api/status",a.status)
 mux.HandleFunc("POST /api/register",a.register)
 mux.HandleFunc("POST /api/login",a.login)
 mux.Handle("POST /api/logout",a.auth(http.HandlerFunc(a.logout)))
 mux.Handle("GET /api/me",a.auth(http.HandlerFunc(a.me)))
 mux.Handle("GET /api/messages",a.auth(http.HandlerFunc(a.messages)))
 mux.Handle("DELETE /api/messages",a.auth(http.HandlerFunc(a.clearMessages)))
 mux.Handle("GET /api/settings",a.auth(http.HandlerFunc(a.getSettings)))
 mux.Handle("POST /api/settings",a.auth(http.HandlerFunc(a.saveSettings)))
 mux.Handle("POST /api/chat",a.auth(http.HandlerFunc(a.chat)))
 mux.HandleFunc("GET /manifest.json",a.static("manifest.json","application/manifest+json"))
 mux.HandleFunc("GET /sw.js",a.static("sw.js","text/javascript; charset=utf-8"))
 mux.HandleFunc("GET /icon.svg",a.static("icon.svg","image/svg+xml"))
 mux.HandleFunc("GET /",a.index)
 port:=os.Getenv("PORT"); if port=="" { port="10000" }
 srv:=&http.Server{Addr:":"+port,Handler:headers(mux),ReadHeaderTimeout:10*time.Second,ReadTimeout:20*time.Second,WriteTimeout:90*time.Second,IdleTimeout:90*time.Second}
 log.Printf("ARTEX AI personal chat listening on port %s",port)
 log.Fatal(srv.ListenAndServe())
}

func headers(next http.Handler) http.Handler { return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 w.Header().Set("X-Content-Type-Options","nosniff"); w.Header().Set("X-Frame-Options","DENY")
 w.Header().Set("Referrer-Policy","no-referrer"); w.Header().Set("Permissions-Policy","camera=(), microphone=(), geolocation=()")
 w.Header().Set("Content-Security-Policy","default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
 next.ServeHTTP(w,r)
 }) }
func write(w http.ResponseWriter,status int,v any){ w.Header().Set("Content-Type","application/json; charset=utf-8"); w.Header().Set("Cache-Control","no-store"); w.WriteHeader(status); _=json.NewEncoder(w).Encode(v) }
func fail(w http.ResponseWriter,status int,msg string){ write(w,status,map[string]any{"error":msg}) }
func decode(w http.ResponseWriter,r *http.Request,v any)bool{
 r.Body=http.MaxBytesReader(w,r.Body,1<<20); defer r.Body.Close()
 if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")),"application/json"){ fail(w,415,"Envie os dados como JSON."); return false }
 if json.NewDecoder(r.Body).Decode(v)!=nil { fail(w,400,"Dados inválidos."); return false }; return true
}
func (a *app) health(w http.ResponseWriter,r *http.Request){ ctx,c:=context.WithTimeout(r.Context(),3*time.Second); defer c(); if a.db.Ping(ctx)!=nil { fail(w,503,"database unavailable"); return }; write(w,200,map[string]bool{"ok":true}) }
func (a *app) status(w http.ResponseWriter,r *http.Request){ var exists bool; if a.db.QueryRow(r.Context(),"SELECT EXISTS(SELECT 1 FROM safe_chat_users)").Scan(&exists)!=nil { fail(w,500,"Não foi possível verificar a conta."); return }; write(w,200,map[string]bool{"initialized":exists}) }
func (a *app) register(w http.ResponseWriter,r *http.Request){
 var in credentials; if !decode(w,r,&in){return}; in.Username=strings.TrimSpace(in.Username)
 if len(in.Username)<3||len(in.Username)>32||strings.ContainsAny(in.Username," \t\r\n"){fail(w,400,"O usuário deve ter de 3 a 32 caracteres e não pode conter espaços.");return}
 if len(in.Password)<10||len(in.Password)>72{fail(w,400,"A senha deve ter entre 10 e 72 caracteres.");return}
 if subtle.ConstantTimeCompare([]byte(in.SetupToken),[]byte(a.bootstrap))!=1{fail(w,403,"Código inicial inválido.");return}
 tx,err:=a.db.Begin(r.Context()); if err!=nil{fail(w,500,"Não foi possível iniciar o cadastro.");return}; defer tx.Rollback(r.Context())
 if _,err=tx.Exec(r.Context(),"SELECT pg_advisory_xact_lock(73192741)");err!=nil{fail(w,500,"Não foi possível reservar o cadastro.");return}
 var count int; if tx.QueryRow(r.Context(),"SELECT COUNT(*) FROM safe_chat_users").Scan(&count)!=nil{fail(w,500,"Não foi possível verificar o cadastro.");return}
 if count>0{fail(w,409,"A conta proprietária já foi criada. Entre com seu login.");return}
 hash,err:=bcrypt.GenerateFromPassword([]byte(in.Password),bcrypt.DefaultCost);if err!=nil{fail(w,500,"Não foi possível proteger a senha.");return}
 var id int64; if err=tx.QueryRow(r.Context(),"INSERT INTO safe_chat_users(username,password_hash) VALUES($1,$2) RETURNING id",in.Username,string(hash)).Scan(&id);err!=nil{fail(w,409,"Não foi possível criar a conta.");return}
 if err=tx.Commit(r.Context());err!=nil{fail(w,500,"Não foi possível concluir o cadastro.");return}
 a.setSession(w,id);write(w,201,map[string]bool{"ok":true})
}
func (a *app) login(w http.ResponseWriter,r *http.Request){
 var in credentials;if !decode(w,r,&in){return};var id int64;var hash string
 err:=a.db.QueryRow(r.Context(),"SELECT id,password_hash FROM safe_chat_users WHERE username=$1",strings.TrimSpace(in.Username)).Scan(&id,&hash)
 if err!=nil||bcrypt.CompareHashAndPassword([]byte(hash),[]byte(in.Password))!=nil{fail(w,401,"Usuário ou senha incorretos.");return}
 a.setSession(w,id);write(w,200,map[string]bool{"ok":true})
}
func(a *app)setSession(w http.ResponseWriter,id int64){
 claims:=jwt.RegisteredClaims{Subject:strconv.FormatInt(id,10),IssuedAt:jwt.NewNumericDate(time.Now()),ExpiresAt:jwt.NewNumericDate(time.Now().Add(12*time.Hour))}
 token,err:=jwt.NewWithClaims(jwt.SigningMethodHS256,claims).SignedString(a.sessionKey);if err!=nil{fail(w,500,"Não foi possível iniciar a sessão.");return}
 http.SetCookie(w,&http.Cookie{Name:"artx_session",Value:token,Path:"/",HttpOnly:true,Secure:true,SameSite:http.SameSiteStrictMode,MaxAge:43200})
}
func(a *app)auth(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 c,err:=r.Cookie("artx_session");if err!=nil{fail(w,401,"Entre novamente para continuar.");return}
 claims:=&jwt.RegisteredClaims{};tok,err:=jwt.ParseWithClaims(c.Value,claims,func(t *jwt.Token)(any,error){if t.Method!=jwt.SigningMethodHS256{return nil,errors.New("invalid signing method")};return a.sessionKey,nil})
 id,parseErr:=strconv.ParseInt(claims.Subject,10,64);if err!=nil||!tok.Valid||parseErr!=nil||id<=0{fail(w,401,"Sua sessão expirou. Entre novamente.");return}
 next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),uidKey,id)))
})}
func uid(r *http.Request)int64{id,_:=r.Context().Value(uidKey).(int64);return id}
func(a *app)logout(w http.ResponseWriter,r *http.Request){http.SetCookie(w,&http.Cookie{Name:"artx_session",Value:"",Path:"/",HttpOnly:true,Secure:true,SameSite:http.SameSiteStrictMode,MaxAge:-1});write(w,200,map[string]bool{"ok":true})}
func(a *app)me(w http.ResponseWriter,r *http.Request){var name string;if a.db.QueryRow(r.Context(),"SELECT username FROM safe_chat_users WHERE id=$1",uid(r)).Scan(&name)!=nil{fail(w,401,"Conta não encontrada.");return};write(w,200,map[string]string{"username":name})}
func(a *app)messages(w http.ResponseWriter,r *http.Request){
 q:=`${tick}SELECT role,content,created_at FROM (SELECT id,role,content,created_at FROM safe_chat_messages WHERE user_id=$1 ORDER BY id DESC LIMIT 100) recent ORDER BY id ASC`${tick}
 rows,err:=a.db.Query(r.Context(),q,uid(r));if err!=nil{fail(w,500,"Não foi possível carregar o histórico.");return};defer rows.Close()
 out:=make([]map[string]any,0,100);for rows.Next(){var role,content string;var when time.Time;if rows.Scan(&role,&content,&when)!=nil{fail(w,500,"Não foi possível ler o histórico.");return};out=append(out,map[string]any{"role":role,"content":content,"created_at":when})};write(w,200,map[string]any{"messages":out})
}
func(a *app)clearMessages(w http.ResponseWriter,r *http.Request){if _,err:=a.db.Exec(r.Context(),"DELETE FROM safe_chat_messages WHERE user_id=$1",uid(r));err!=nil{fail(w,500,"Não foi possível limpar o histórico.");return};write(w,200,map[string]bool{"ok":true})}
func(a *app)getSettings(w http.ResponseWriter,r *http.Request){
 var provider,base,model,enc string;err:=a.db.QueryRow(r.Context(),"SELECT provider,base_url,model,api_key_enc FROM safe_chat_settings WHERE user_id=$1",uid(r)).Scan(&provider,&base,&model,&enc)
 if errors.Is(err,pgx.ErrNoRows){write(w,200,map[string]any{"provider":"openai-compatible","base_url":"https://api.openai.com/v1","model":"","api_key_set":false});return}
 if err!=nil{fail(w,500,"Não foi possível carregar as configurações.");return};write(w,200,map[string]any{"provider":provider,"base_url":base,"model":model,"api_key_set":enc!=""})
}
func allowedHost(host string)bool{host=strings.ToLower(strings.TrimSuffix(host,"."));for _,v:=range []string{"api.openai.com","openrouter.ai","api.groq.com","generativelanguage.googleapis.com"}{if host==v||strings.HasSuffix(host,"."+v){return true}};return false}
func(a *app)saveSettings(w http.ResponseWriter,r *http.Request){
 var in settingsInput;if !decode(w,r,&in){return};in.Provider=strings.TrimSpace(in.Provider);in.Model=strings.TrimSpace(in.Model);in.BaseURL=strings.TrimSpace(in.BaseURL)
 if in.Provider!="openai-compatible"&&in.Provider!="anthropic"{fail(w,400,"Provedor não suportado.");return}
 if len(in.Model)<2||len(in.Model)>120{fail(w,400,"Informe o nome do modelo.");return}
 if in.Provider=="anthropic"{in.BaseURL="https://api.anthropic.com/v1"}else{
 if in.BaseURL==""{in.BaseURL="https://api.openai.com/v1"};u,err:=url.Parse(in.BaseURL)
 if err!=nil||u.Scheme!="https"||u.Host==""||u.User!=nil||u.Port()!=""||!allowedHost(u.Hostname())||isPrivate(u.Hostname()){fail(w,400,"Use uma URL HTTPS do OpenAI, OpenRouter, Groq ou Google AI.");return}
 }
 var encrypted string;err:=a.db.QueryRow(r.Context(),"SELECT api_key_enc FROM safe_chat_settings WHERE user_id=$1",uid(r)).Scan(&encrypted)
 if err!=nil&&!errors.Is(err,pgx.ErrNoRows){fail(w,500,"Não foi possível atualizar as configurações.");return}
 if in.APIKey!=""{if len(in.APIKey)>4096{fail(w,400,"Chave muito longa.");return};encrypted,err=a.encrypt(in.APIKey);if err!=nil{fail(w,500,"Não foi possível proteger a chave.");return}}
 if encrypted==""{fail(w,400,"Informe a chave de API do provedor.");return}
 q:=`${tick}INSERT INTO safe_chat_settings(user_id,provider,base_url,model,api_key_enc,updated_at) VALUES($1,$2,$3,$4,$5,NOW()) ON CONFLICT(user_id) DO UPDATE SET provider=EXCLUDED.provider,base_url=EXCLUDED.base_url,model=EXCLUDED.model,api_key_enc=EXCLUDED.api_key_enc,updated_at=NOW()`${tick}
 if _,err=a.db.Exec(r.Context(),q,uid(r),in.Provider,in.BaseURL,in.Model,encrypted);err!=nil{fail(w,500,"Não foi possível salvar a configuração.");return};write(w,200,map[string]bool{"ok":true,"api_key_set":true})
}
func isPrivate(host string)bool{if strings.EqualFold(host,"localhost")||strings.HasSuffix(strings.ToLower(host),".local"){return true};ip:=net.ParseIP(host);return ip!=nil&&(ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsUnspecified())}
func(a *app)encrypt(value string)(string,error){b,e:=aes.NewCipher(a.encKey[:]);if e!=nil{return "",e};g,e:=cipher.NewGCM(b);if e!=nil{return "",e};n:=make([]byte,g.NonceSize());if _,e=rand.Read(n);e!=nil{return "",e};sealed:=g.Seal(n,n,[]byte(value),nil);return base64.RawStdEncoding.EncodeToString(sealed),nil}
func(a *app)decrypt(value string)(string,error){raw,e:=base64.RawStdEncoding.DecodeString(value);if e!=nil{return "",e};b,e:=aes.NewCipher(a.encKey[:]);if e!=nil{return "",e};g,e:=cipher.NewGCM(b);if e!=nil{return "",e};if len(raw)<g.NonceSize(){return "",errors.New("invalid key")};plain,e:=g.Open(nil,raw[:g.NonceSize()],raw[g.NonceSize():],nil);return string(plain),e}
func(a *app)chat(w http.ResponseWriter,r *http.Request){
 var in chatInput;if !decode(w,r,&in){return};in.Message=strings.TrimSpace(in.Message);if in.Message==""||len(in.Message)>12000{fail(w,400,"A mensagem deve ter até 12.000 caracteres.");return}
 var provider,base,model,encrypted string;err:=a.db.QueryRow(r.Context(),"SELECT provider,base_url,model,api_key_enc FROM safe_chat_settings WHERE user_id=$1",uid(r)).Scan(&provider,&base,&model,&encrypted)
 if err!=nil||encrypted==""{fail(w,412,"Configure seu provedor de IA nas configurações antes de conversar.");return}
 key,err:=a.decrypt(encrypted);if err!=nil{fail(w,500,"Não foi possível abrir a chave salva.");return}
 var msgID int64;if err=a.db.QueryRow(r.Context(),"INSERT INTO safe_chat_messages(user_id,role,content) VALUES($1,'user',$2) RETURNING id",uid(r),in.Message).Scan(&msgID);err!=nil{fail(w,500,"Não foi possível salvar a mensagem.");return}
 q:=`${tick}SELECT role,content FROM (SELECT id,role,content FROM safe_chat_messages WHERE user_id=$1 AND id<=$2 ORDER BY id DESC LIMIT 24) recent ORDER BY id ASC`${tick}
 rows,err:=a.db.Query(r.Context(),q,uid(r),msgID);if err!=nil{fail(w,500,"Não foi possível recuperar o contexto.");return};history:=make([]chatMessage,0,24)
 for rows.Next(){var m chatMessage;if rows.Scan(&m.Role,&m.Content)!=nil{rows.Close();fail(w,500,"Contexto inválido.");return};history=append(history,m)};rows.Close()
 ctx,cancel:=context.WithTimeout(r.Context(),70*time.Second);defer cancel();answer,err:=a.ask(ctx,provider,base,model,key,history)
 if err!=nil{log.Printf("AI provider request failed: %v",err);fail(w,502,"O provedor de IA não respondeu. Confira modelo, chave e limite da conta.");return}
 if _,err=a.db.Exec(r.Context(),"INSERT INTO safe_chat_messages(user_id,role,content) VALUES($1,'assistant',$2)",uid(r),answer);err!=nil{fail(w,500,"Resposta recebida, mas não foi possível salvar o histórico.");return}
 write(w,200,map[string]string{"reply":answer})
}
func(a *app)ask(ctx context.Context,provider,base,model,key string,history []chatMessage)(string,error){
 system:="Você é ARTEX AI, um assistente pessoal geral. Responda no idioma da última mensagem do usuário, usando português do Brasil quando apropriado. Seja claro, útil e honesto. Este serviço oferece somente conversa: você não possui ferramentas, não executa comandos, não acessa arquivos, não navega na internet e não controla sistemas. Não afirme ter executado ações externas. Não forneça instruções operacionais para invadir ou comprometer sistemas; em segurança digital, priorize conceitos gerais, prevenção e defesa."
 if provider=="anthropic"{
 type item struct{Role string `json:"role"`;Content string `json:"content"`};msgs:=make([]item,0,len(history));for _,m:=range history{msgs=append(msgs,item{m.Role,m.Content})}
 payload,_:=json.Marshal(map[string]any{"model":model,"max_tokens":1400,"system":system,"messages":msgs})
 req,e:=http.NewRequestWithContext(ctx,"POST","https://api.anthropic.com/v1/messages",strings.NewReader(string(payload)));if e!=nil{return "",e}
 req.Header.Set("Content-Type","application/json");req.Header.Set("x-api-key",key);req.Header.Set("anthropic-version","2023-06-01")
 resp,e:=a.client.Do(req);if e!=nil{return "",e};defer resp.Body.Close();data,_:=io.ReadAll(io.LimitReader(resp.Body,1<<20));if resp.StatusCode<200||resp.StatusCode>=300{return "",fmt.Errorf("provider status %d",resp.StatusCode)}
 var out struct{Content []struct{Type string `json:"type"`;Text string `json:"text"`} `json:"content"`};if e=json.Unmarshal(data,&out);e!=nil{return "",e};parts:=[]string{};for _,p:=range out.Content{if p.Type=="text"&&p.Text!=""{parts=append(parts,p.Text)}};if len(parts)==0{return "",errors.New("empty response")};return strings.Join(parts,"
"),nil
 }
 endpoint:=strings.TrimRight(base,"/");if !strings.HasSuffix(endpoint,"/chat/completions"){endpoint+="/chat/completions"};u,e:=url.Parse(endpoint);if e!=nil||u.Scheme!="https"||!allowedHost(u.Hostname()){return "",errors.New("invalid endpoint")}
 type item struct{Role string `json:"role"`;Content string `json:"content"`};msgs:=[]item{{"system",system}};for _,m:=range history{msgs=append(msgs,item{m.Role,m.Content})}
 payload,_:=json.Marshal(map[string]any{"model":model,"messages":msgs,"max_tokens":1400,"temperature":0.5})
 req,e:=http.NewRequestWithContext(ctx,"POST",endpoint,strings.NewReader(string(payload)));if e!=nil{return "",e};req.Header.Set("Content-Type","application/json");req.Header.Set("Authorization","Bearer "+key)
 resp,e:=a.client.Do(req);if e!=nil{return "",e};defer resp.Body.Close();data,_:=io.ReadAll(io.LimitReader(resp.Body,1<<20));if resp.StatusCode<200||resp.StatusCode>=300{return "",fmt.Errorf("provider status %d",resp.StatusCode)}
 var out struct{Choices []struct{Message struct{Content string `json:"content"`} `json:"message"`} `json:"choices"`};if e=json.Unmarshal(data,&out);e!=nil{return "",e};if len(out.Choices)==0||strings.TrimSpace(out.Choices[0].Message.Content)==""{return "",errors.New("empty response")};return out.Choices[0].Message.Content,nil
}
func(a *app)static(name,kind string)http.HandlerFunc{return func(w http.ResponseWriter,r *http.Request){data,e:=os.ReadFile(filepath.Join("static",name));if e!=nil{http.NotFound(w,r);return};w.Header().Set("Content-Type",kind);if name=="sw.js"{w.Header().Set("Service-Worker-Allowed","/")};_,_=w.Write(data)}}
func(a *app)index(w http.ResponseWriter,r *http.Request){if r.URL.Path!="/"{http.NotFound(w,r);return};data,e:=os.ReadFile(filepath.Join("static","index.html"));if e!=nil{http.Error(w,"UI unavailable",500);return};w.Header().Set("Content-Type","text/html; charset=utf-8");w.Header().Set("Cache-Control","no-store");_,_=w.Write(data)}
