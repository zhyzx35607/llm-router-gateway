curl -N -sS 'http://127.0.0.1:38111/v1/chat/completions' \
  -H 'Content-Type: application/json' \
  -H 'Accept: text/event-stream' \
  -H 'X-Gateway-Trial-Diagnostics: 1' \
  -H "Authorization: Bearer ${GATEWAY_API_KEY}" \
  --data-binary '{"model":"console-chat-curl-smoke","messages":[{"role":"user","content":"请原样回显：中文；单引号 '\''；双引号 \"；反斜杠 \\；${value}；反引号 `；& 与 <标签>。\n下一行继续复现。"}],"stream":true}'
