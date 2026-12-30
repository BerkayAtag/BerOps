@echo off
setlocal
set "OLLAMA_HOST=http://127.0.0.1:11434"
where ollama.exe >nul 2>&1 || (echo Ollama gerekli / Ollama required & exit /b 1)
ollama.exe show qwen3.5:4b >nul 2>&1 && exit /b 0
ollama.exe pull qwen3.5:4b
exit /b %errorlevel%
