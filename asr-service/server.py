"""100% offline, free, zero-PyTorch HTTP ASR + Russian translation service for LiteMedia.

Pipeline:
  1. faster-whisper (small, int8 CPU, Silero VAD) transcribes/translates ANY spoken language
     (EN, JP, DE, FR, ES, KO, etc.) into timestamped English segments (or keeps Russian natively).
  2. CTranslate2 Opus-MT EN->RU (int8 CPU + sentencepiece, ~100ms per 30s chunk) translates
     English -> Russian completely offline with zero PyTorch, zero API keys, zero geo-blocks.

Endpoints:
  GET  /health      -> {"status":"ok","model":"...","ru_ready":bool}
  POST /transcribe  -> WAV bytes in body -> {"language":"en","translated_ru":true,"cues":[...]}
  POST /translate   -> JSON {"lines":[...]} -> {"lines":[...]}
"""

import json
import os
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import ctranslate2
import sentencepiece as spm
from faster_whisper import WhisperModel
from huggingface_hub import snapshot_download

MODEL_NAME = os.environ.get("WHISPER_MODEL", "small")
COMPUTE_TYPE = os.environ.get("WHISPER_COMPUTE_TYPE", "int8")
CPU_THREADS = int(os.environ.get("WHISPER_THREADS", "4"))
CT2_EN_RU_REPO = os.environ.get("CT2_EN_RU_REPO", "jiangzhuo9357/opus-mt-en-ru-ct2")
PORT = int(os.environ.get("ASR_PORT", "8097"))

_model_lock = threading.Lock()
_infer_lock = threading.Lock()
_trans_lock = threading.Lock()

_whisper = None
_translator = None
_sp_src = None
_sp_tgt = None


def get_whisper() -> WhisperModel:
    global _whisper
    if _whisper is None:
        with _model_lock:
            if _whisper is None:
                print(f"[asr] Loading faster-whisper model={MODEL_NAME} compute={COMPUTE_TYPE} threads={CPU_THREADS}", flush=True)
                _whisper = WhisperModel(
                    MODEL_NAME,
                    device="cpu",
                    compute_type=COMPUTE_TYPE,
                    cpu_threads=CPU_THREADS,
                    download_root=os.environ.get("HF_HOME", "/cache"),
                )
                print("[asr] Whisper model ready", flush=True)
    return _whisper


def ensure_translator() -> bool:
    global _translator, _sp_src, _sp_tgt
    if _translator is not None:
        return True
    with _trans_lock:
        if _translator is not None:
            return True
        try:
            print(f"[asr] Downloading/loading CTranslate2 EN->RU model {CT2_EN_RU_REPO}...", flush=True)
            model_dir = snapshot_download(
                repo_id=CT2_EN_RU_REPO,
                cache_dir=os.environ.get("HF_HOME", "/cache"),
            )
            sp_src = spm.SentencePieceProcessor()
            sp_src.load(os.path.join(model_dir, "source.spm"))
            sp_tgt = spm.SentencePieceProcessor()
            sp_tgt.load(os.path.join(model_dir, "target.spm"))
            tr = ctranslate2.Translator(
                model_dir,
                device="cpu",
                compute_type="int8",
                intra_threads=CPU_THREADS,
            )
            _sp_src = sp_src
            _sp_tgt = sp_tgt
            _translator = tr
            print("[asr] CTranslate2 EN->RU translator ready", flush=True)
            return True
        except Exception as exc:
            print(f"[asr] Failed loading EN->RU translator: {exc}", flush=True)
            return False


def translate_batch_en_ru(lines: list[str]) -> list[str]:
    if not lines or not ensure_translator():
        return lines
    out = list(lines)
    non_empty_idx = [i for i, s in enumerate(lines) if s.strip()]
    if not non_empty_idx:
        return out
    try:
        tokens_batch = [_sp_src.encode(lines[i].strip(), out_type=str) + ["</s>"] for i in non_empty_idx]
        results = _translator.translate_batch(tokens_batch, beam_size=2, max_decoding_length=256)
        for idx, res in zip(non_empty_idx, results):
            if res.hypotheses:
                toks = [t for t in res.hypotheses[0] if t != "</s>"]
                decoded = _sp_tgt.decode(toks).strip()
                if decoded:
                    out[idx] = decoded
    except Exception as exc:
        print(f"[asr] translate_batch error: {exc}", flush=True)
    return out


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        print(f"[asr] {self.address_string()} - {fmt % args}", flush=True)

    def _send_json(self, code: int, obj: dict):
        raw = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path == "/health":
            self._send_json(200, {
                "status": "ok",
                "model": MODEL_NAME,
                "loaded": _whisper is not None,
                "ru_ready": _translator is not None,
            })
            return
        self._send_json(404, {"error": "not found"})

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        if length <= 0 or length > 25 * 1024 * 1024:
            self._send_json(400, {"error": "invalid body size"})
            return
        body = self.rfile.read(length)

        if self.path.startswith("/translate"):
            try:
                data = json.loads(body.decode("utf-8"))
                lines = [str(x) for x in data.get("lines", [])]
                out = translate_batch_en_ru(lines)
                self._send_json(200, {"lines": out})
            except Exception as exc:
                self._send_json(500, {"error": str(exc)})
            return

        if not self.path.startswith("/transcribe"):
            self._send_json(404, {"error": "not found"})
            return

        tmp_path = None
        try:
            with tempfile.NamedTemporaryFile(suffix=".wav", delete=False) as tf:
                tf.write(body)
                tmp_path = tf.name
            model = get_whisper()
            with _infer_lock:
                segments, info = model.transcribe(
                    tmp_path,
                    task="translate",
                    beam_size=1,
                    best_of=1,
                    vad_filter=True,
                    vad_parameters={"min_silence_duration_ms": 500},
                    condition_on_previous_text=False,
                )
                lang = info.language or ""
                if lang == "ru":
                    segments, info = model.transcribe(
                        tmp_path,
                        language="ru",
                        task="transcribe",
                        beam_size=1,
                        best_of=1,
                        vad_filter=True,
                        vad_parameters={"min_silence_duration_ms": 500},
                        condition_on_previous_text=False,
                    )
                raw_cues = []
                for seg in segments:
                    txt = seg.text.strip()
                    if not txt:
                        continue
                    raw_cues.append({
                        "start": round(float(seg.start), 2),
                        "end": round(float(seg.end), 2),
                        "text": txt,
                    })

            translated_ru = lang == "ru"
            if lang != "ru" and raw_cues:
                ru_lines = translate_batch_en_ru([c["text"] for c in raw_cues])
                for c, ru in zip(raw_cues, ru_lines):
                    c["text"] = ru
                translated_ru = _translator is not None

            self._send_json(200, {
                "language": lang,
                "translated_ru": translated_ru,
                "cues": raw_cues,
            })
        except Exception as exc:
            self._send_json(500, {"error": str(exc)})
        finally:
            if tmp_path and os.path.exists(tmp_path):
                try:
                    os.remove(tmp_path)
                except OSError:
                    pass


if __name__ == "__main__":
    print(f"[asr] Listening on 0.0.0.0:{PORT} (Whisper={MODEL_NAME} + CT2 {CT2_EN_RU_REPO})", flush=True)
    server = ThreadingHTTPServer(("0.0.0.0", PORT), Handler)
    server.serve_forever()
