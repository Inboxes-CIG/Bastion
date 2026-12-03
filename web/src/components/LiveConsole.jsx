import { useEffect, useRef, useState } from 'react'
import { Button } from './UI.jsx'
import { getToken } from '../api.js'
import { t } from '../i18n.js'

const MAX_LINES = 5000

function lineClass(line) {
  if (/\s5\d\d\s/.test(line)) return 'text-rose-400'
  if (/\s4\d\d\s/.test(line)) return 'text-amber-300'
  return 'text-slate-300'
}

export default function LiveConsole() {
  const [lines, setLines] = useState([])
  const [status, setStatus] = useState('connecting')
  const [paused, setPaused] = useState(false)
  const [follow, setFollow] = useState(true)
  const [nonce, setNonce] = useState(0)
  const pausedRef = useRef(false)
  const scrollRef = useRef(null)

  useEffect(() => { pausedRef.current = paused }, [paused])

  useEffect(() => {
    if (paused) {
      setStatus('paused')
      return
    }
    let cancelled = false
    const controller = new AbortController()
    setStatus('connecting')

    const run = async () => {
      try {
        const token = getToken()
        const res = await fetch('/api/v1/logs/stream', {
          headers: token ? { Authorization: 'Bearer ' + token } : {},
          signal: controller.signal,
        })
        if (!res.ok) throw new Error('HTTP ' + res.status)
        if (!res.body) throw new Error('streaming not supported')
        setStatus('connected')
        const reader = res.body.getReader()
        const decoder = new TextDecoder()
        let buf = ''
        while (!cancelled) {
          const { value, done } = await reader.read()
          if (done) break
          buf += decoder.decode(value, { stream: true })
          let idx
          while ((idx = buf.indexOf('\n')) >= 0) {
            const raw = buf.slice(0, idx)
            buf = buf.slice(idx + 1)
            if (!raw.trim()) continue
            let msg
            try { msg = JSON.parse(raw) } catch { continue }
            if (msg.heartbeat) continue
            if (!msg.line || pausedRef.current) continue
            setLines(prev => {
              const next = prev.length >= MAX_LINES ? prev.slice(prev.length - MAX_LINES + 1) : prev.slice()
              next.push(msg.line)
              return next
            })
          }
        }
        if (!cancelled) setStatus('disconnected')
      } catch (e) {
        if (!cancelled && e.name !== 'AbortError') setStatus('error')
      }
    }
    run()
    return () => {
      cancelled = true
      controller.abort()
    }
  }, [paused, nonce])

  useEffect(() => {
    if (follow && scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight
    }
  }, [lines, follow])

  const onScroll = () => {
    const el = scrollRef.current
    if (!el) return
    setFollow(el.scrollHeight - el.scrollTop - el.clientHeight < 40)
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-sm">
          <span className={`inline-block w-2.5 h-2.5 rounded-full ${
            paused ? 'bg-amber-500' : status === 'connected' ? 'bg-emerald-500' : status === 'connecting' ? 'bg-sky-500' : 'bg-rose-500'
          }`} />
          <span className="text-slate-600">
            {paused ? t('Pausiert') : status === 'connected' ? t('Verbunden') : status === 'connecting' ? t('Verbinde...') : t('Getrennt')}
          </span>
          <span className="text-xs text-slate-400">{lines.length} {t('Zeilen')}</span>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" onClick={() => setPaused(p => !p)}>{paused ? t('Fortsetzen') : t('Pause')}</Button>
          <Button variant={follow ? 'success' : 'secondary'} onClick={() => setFollow(f => !f)}>{follow ? t('Folgen: an') : t('Folgen: aus')}</Button>
          <Button variant="secondary" onClick={() => setNonce(n => n + 1)}>{t('Neu verbinden')}</Button>
          <Button variant="secondary" onClick={() => setLines([])}>{t('Leeren')}</Button>
        </div>
      </div>
      <div ref={scrollRef} onScroll={onScroll} className="h-[65vh] overflow-auto rounded-xl bg-slate-950 border border-slate-800 p-3 font-mono text-[11px] leading-5">
        {lines.length === 0 ? (
          <div className="text-slate-500">{t('Warte auf Logzeilen...')}</div>
        ) : (
          lines.map((line, i) => (
            <div key={i} className={`whitespace-pre-wrap break-all ${lineClass(line)}`}>{line}</div>
          ))
        )}
      </div>
    </div>
  )
}
