package main

const homeHTML = `<!doctype html>
<html lang="ko">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Frontier File Share</title>
<style>
*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f5f1e9;color:#242b2a;font:16px/1.5 system-ui,sans-serif}main{width:min(94vw,520px);padding:38px;background:#fff;border:1px solid #d8d4c9;border-radius:16px;box-shadow:0 12px 35px #26352b16}h1{font-size:29px;margin:0 0 7px}p{color:#52605b}label{display:block;font-weight:650;margin-top:20px}input{display:block;width:100%;margin-top:7px;padding:11px;border:1px solid #aaa;border-radius:8px;font:inherit}button{margin-top:22px;padding:11px 18px;background:#164a40;color:white;border:0;border-radius:8px;font:inherit;cursor:pointer}button:disabled{opacity:.55;cursor:wait}#result{margin-top:20px;overflow-wrap:anywhere}a{color:#0b6353}small{display:block;margin-top:20px;color:#66736d}
</style>
</head>
<body><main>
<h1>파일 공유</h1>
<p>허용 형식: TXT, PDF, PNG, JPG · 최대 10 MiB</p>
<form id="upload-form">
<label for="token">업로드 토큰</label><input id="token" type="password" autocomplete="off" required>
<label for="file">파일</label><input id="file" type="file" accept=".txt,.pdf,.png,.jpg,.jpeg" required>
<button type="submit">업로드하고 링크 만들기</button>
</form>
<div id="result" role="status" aria-live="polite"></div>
<small>링크를 아는 사람은 누구나 다운로드할 수 있습니다. 민감한 파일은 올리지 마세요.</small>
</main><script src="/app.js"></script></body></html>`

const appJS = `const form = document.getElementById('upload-form');
const result = document.getElementById('result');
form.addEventListener('submit', async (event) => {
  event.preventDefault();
  result.textContent = '업로드 중…';
  const button = form.querySelector('button');
  button.disabled = true;
  try {
    const body = new FormData();
    body.append('file', document.getElementById('file').files[0]);
    const response = await fetch('/api/upload', {
      method: 'POST',
      headers: { Authorization: 'Bearer ' + document.getElementById('token').value },
      body
    });
    if (!response.ok) throw new Error((await response.text()).trim());
    const { url } = await response.json();
    const link = document.createElement('a');
    link.href = url;
    link.textContent = url;
    result.replaceChildren(link);
    document.getElementById('file').value = '';
  } catch (error) {
    result.textContent = error.message;
  } finally {
    button.disabled = false;
  }
});`
