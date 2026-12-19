: "${GATEWAY_API_KEY:?请先设置环境变量 GATEWAY_API_KEY}"
curl -N --request POST \
  --fail-with-body \
  --url 'http://127.0.0.1:48165/v1/chat/completions' \
  --header "Authorization: Bearer ${GATEWAY_API_KEY}" \
  --header 'Content-Type: application/json' \
  --data-raw '{"max_tokens":48,"messages":[{"content":"Return the exact local fixture echo.","role":"system"},{"content":"stream: 中文第一行\n第二行：'"'"'单引号'"'"' 和 \"双引号\"；反斜杠 \\、变量 ${value}、反引号 `、\u0026 与 \u003ctag\u003e","role":"user"}],"model":"quickstart-chat","stream":true,"temperature":0}'
