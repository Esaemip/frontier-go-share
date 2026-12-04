# Frontier File Share

Go 표준 라이브러리로 만든 파일 업로드 및 공유 서비스입니다. TXT, PDF, PNG, JPG/JPEG 파일을 최대 10 MiB까지 업로드하고, 무작위 공유 링크로 다운로드할 수 있습니다.

## 실행

Go 1.22 이상이 필요하며, 현재 지원되는 최신 버전 사용을 권장합니다.

```powershell
$env:UPLOAD_TOKEN = '32자-이상의-예측하기-어려운-임의-문자열'
$env:PUBLIC_BASE_URL = 'http://localhost:8080'
go run .
```

이 작업 폴더에는 검증에 사용한 Go 1.27.4 도구가 `.tools/go/bin/go.exe`에 있습니다. 시스템에 Go를 설치하지 않았다면 위 명령의 `go` 대신 PowerShell에서 `& '.\.tools\go\bin\go.exe' run .`을 사용하세요. `.tools`는 Git에 포함되지 않습니다.

웹 UI: `http://localhost:8080/`

`DATA_DIR`의 기본값은 `./data`이며, 저장 데이터는 Git에서 제외됩니다. 운영 서버에서는 영속 디스크 경로를 지정하세요. `ADDR`의 기본값은 `:8080`입니다.

## curl

```powershell
curl.exe -X POST http://localhost:8080/api/upload `
  -H "Authorization: Bearer $env:UPLOAD_TOKEN" `
  -F "file=@sample.txt;type=text/plain"
```

응답의 `url`을 이용해 다운로드합니다.

```powershell
curl.exe -L -OJ "http://localhost:8080/files/<응답의-ID>"
```

macOS/Linux에서는 줄 연결 기호를 `\`로 바꾸고 `UPLOAD_TOKEN`을 셸 환경 변수로 설정하면 됩니다.

## 보안 설계

- 업로드에는 32자 이상의 서버 측 토큰이 필요합니다. 웹 화면은 토큰을 브라우저 저장소에 남기지 않습니다.
- 파일 크기를 10 MiB로 제한하고, 요청 전체도 11 MiB로 제한합니다.
- 확장자와 multipart MIME 선언, 실제 첫 512바이트의 유형을 모두 대조합니다. 허용 형식만 받습니다.
- 원본 파일명은 경로로 사용하지 않고, 128비트 난수 ID를 파일명으로 사용합니다. 다운로드 ID도 엄격히 검증합니다.
- 저장 디렉터리와 파일 권한은 각각 0700, 0600입니다. HTTP 정적 파일 서비스로 저장 디렉터리를 공개하지 않습니다.
- 다운로드는 `Content-Disposition: attachment`와 `X-Content-Type-Options: nosniff`를 설정합니다.
- 링크를 아는 사람은 누구나 다운로드할 수 있습니다. 비밀 자료는 업로드하지 마세요. 링크 만료·삭제·사용자 계정 기능은 이 미션 범위에 없습니다.

## 테스트

```powershell
go test ./...
```

이 작업 공간에서는 `go test ./...`가 통과했고, 로컬 서버에서 `curl` 업로드·다운로드 후 SHA-256이 일치함을 확인했습니다.

업로드와 다운로드, 인증 실패, 확장자·MIME·내용 불일치, 빈 파일·크기 초과, 잘못된 다운로드 ID를 검증합니다.

## 외부 배포

Docker가 동작하는 서버에서 예를 들면 다음과 같이 실행할 수 있습니다.

```sh
docker build -t frontier-file-share .
docker run -d --name frontier-file-share --restart unless-stopped \
  -p 127.0.0.1:8080:8080 -v frontier-data:/data \
  -e UPLOAD_TOKEN='<32자 이상 난수>' \
  -e PUBLIC_BASE_URL='https://files.example.com' \
  frontier-file-share
```

도메인의 DNS A 레코드를 서버의 공인 IP로 설정하고 80/443 포트를 엽니다. 서버에 Caddy를 설치한 뒤 `Caddyfile.example`의 도메인을 실제 도메인으로 바꾸어 `/etc/caddy/Caddyfile`에 놓고 `sudo systemctl reload caddy`를 실행합니다. Caddy가 HTTPS 요청을 `127.0.0.1:8080`으로 전달합니다. 영속 볼륨 없이 재배포하면 파일이 사라집니다. 업로드 토큰이 HTTP로 전송되지 않도록 HTTPS가 준비된 뒤 외부에서 사용하세요.

배포 뒤 `/healthz`가 204를 반환하는지, 외부 네트워크에서 웹 업로드 및 `curl` 업로드·다운로드가 되는지 확인하세요. 실제 도메인과 공유 링크는 확인한 뒤 블로그 글에 넣습니다.

### 임시 공개 테스트

서버 계정 없이 잠시 외부 접속을 시험할 때는 [Cloudflare Quick Tunnel](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/)을 사용할 수 있습니다. `cloudflared tunnel --url http://127.0.0.1:8080`으로 발급된 `https://….trycloudflare.com` 주소를 `PUBLIC_BASE_URL`로 설정하고 Go 서버를 다시 시작해야 업로드 응답에도 공개 링크가 들어갑니다. 이 주소는 터널 프로세스가 종료되면 사라지고, PC가 꺼져도 서비스가 중단됩니다. 미션 최종 배포에는 영속 저장 공간이 있는 외부 서버를 사용하세요.
