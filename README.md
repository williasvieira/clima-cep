# Clima por CEP — Go Expert

API HTTP em Go, sem dependências externas de código. ViaCEP identifica cidade/UF; WeatherAPI fornece temperatura atual. A consulta usa cidade, UF e país, mas a resolução geográfica depende do provedor climático.

**URL Cloud Run:** pendente de implantação; não existe URL pública verificada nesta entrega.

## Contrato

GET `/01001000` ou `/weather/01001000`. CEP estritamente de oito dígitos ASCII, sem hífen.

Exemplo simulado (HTTP 200): `{"temp_C":28.5,"temp_F":83.3,"temp_K":301.5}`.

Adotamos a fórmula expressa K=C+273 do desafio. O exemplo original (301.65) usa 273.15, que é o valor científico correto. Para adotar este último, altere `convert` e seus testes. Valores arredondados a duas casas, representados como números JSON.

| HTTP | Corpo |
|---|---|
| 422 | invalid zipcode |
| 404 | can not find zipcode |
| 502 | upstream service unavailable |
| 504 | upstream timeout (prazo global) |
| 405 | method not allowed |

GET `/healthz` verifica o processo sem consultar serviços externos. As requisições externas têm timeout individual de 5 segundos e prazo global de 8 segundos. Erros externos não são confundidos com CEP inexistente.

## Docker local

Crie uma chave em https://www.weatherapi.com/ e copie `.env.example` para `.env`, preenchendo WEATHER_API_KEY. Nunca versione esse arquivo.

```sh
docker build -t clima-cep .
docker run --rm -p 8080:8080 --env-file .env clima-cep
curl -i http://localhost:8080/01001000
curl -i http://localhost:8080/123
```

Testes exclusivamente com Docker:

```sh
docker build --target test -t clima-cep-test .
```

Sem Docker (Go 1.23+):

```sh
go test -race -cover ./...
go vet ./...
```

Testes usam servidores HTTP simulados, sem chave real. Dockerfile não executado no ambiente de entrega.

## Cloud Run

No Google Cloud Shell, selecione um projeto com faturamento habilitado e permissões para Cloud Run, Cloud Build, Artifact Registry, IAM e Secret Manager. Podem existir custos mesmo com franquias gratuitas. Os comandos abaixo assumem Bash e execução a partir da raiz do projeto.

```sh
PROJECT_ID="SEU_PROJETO"
REGION="us-central1"
gcloud config set project "$PROJECT_ID"
gcloud services enable run.googleapis.com cloudbuild.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com iam.googleapis.com

gcloud iam service-accounts create clima-cep-runtime
SA="clima-cep-runtime@${PROJECT_ID}.iam.gserviceaccount.com"
read -rs -p 'WeatherAPI key: ' WEATHER_API_KEY; echo
printf '%s' "$WEATHER_API_KEY" | gcloud secrets create clima-cep-weather-key --data-file=-
unset WEATHER_API_KEY
gcloud secrets add-iam-policy-binding clima-cep-weather-key --member="serviceAccount:$SA" --role=roles/secretmanager.secretAccessor

gcloud run deploy clima-cep --source . --region "$REGION" --allow-unauthenticated --service-account "$SA" --set-secrets WEATHER_API_KEY=clima-cep-weather-key:1 --port 8080 --min-instances 0 --max-instances 2

URL=$(gcloud run services describe clima-cep --region "$REGION" --format='value(status.url)')
echo "$URL"
curl -i "$URL/healthz"
curl -i "$URL/01001000"
curl -i "$URL/123"
```

Os comandos de criação pressupõem recursos novos. Se a conta de serviço ou segredo já existir, reutilize-os após verificar permissões; para nova chave, use `gcloud secrets versions add` e ajuste a versão no deploy. O administrador pode precisar conceder permissões de build e de uso da conta de serviço. A política organizacional pode impedir acesso público. Atualize este README com a URL efetiva depois da verificação. A exposição pública consome a quota WeatherAPI; monitore uso, orçamento e considere autenticação em produção.

Referências: https://cloud.google.com/run/docs/deploying-source-code e https://cloud.google.com/run/docs/configuring/services/secrets.

## GitHub

Crie um repositório exclusivo vazio chamado `clima-cep`. Se restaurar o bundle, use `git clone -b main clima-cep.bundle clima-cep`, depois `git remote set-url origin https://github.com/SEU-USUARIO/clima-cep.git` e `git push -u origin main`. Se usar o ZIP sem histórico, inicialize com `git init -b main`, `git add .`, `git commit -m "Initial implementation"`, `git remote add origin ...` e `git push -u origin main`.
