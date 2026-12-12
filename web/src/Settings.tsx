import { useEffect, useState } from 'react'
import { Button, Card, Collapse, Form, Stack } from 'react-bootstrap'
import { api } from './api'
import DsdSettings from './DsdSettings'
import { ChevronIcon } from './icons'

const openKey = 'go-upnp-player.settings-open'

interface Props {
  scanning: boolean
  tracks: number
  onError: (msg: string) => void
  dsdApplying: boolean // the server is still applying a DSD change (state.dsdApplying)
  dsdPlaying: boolean // a DSD track is heard
}

// Settings: a card on the main page, its parts under headings like those of the track
// properties, none of them folding on its own.
export default function Settings({ scanning, tracks, onError, dsdApplying, dsdPlaying }: Props) {
  const [text, setText] = useState('')
  const [checkUpdate, setCheckUpdate] = useState(false)
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null)
  // whether the card body is shown: a per-browser convenience, as for the equalizer
  const [open, setOpen] = useState(() => {
    try {
      return localStorage.getItem(openKey) !== '0'
    } catch {
      return true // no storage: the card is just not remembered
    }
  })
  useEffect(() => {
    try {
      localStorage.setItem(openKey, open ? '1' : '0')
    } catch {
      // no storage: the card is just not remembered
    }
  }, [open])

  useEffect(() => {
    api
      .settings()
      .then((s) => {
        setText(s.roots.join('\n'))
        setCheckUpdate(s.checkUpdate)
      })
      .catch((e) => setMsg({ ok: false, text: String(e) }))
  }, [])

  const act = async (p: Promise<void>, ok: string) => {
    try {
      await p
      setMsg({ ok: true, text: ok })
    } catch (e) {
      setMsg({ ok: false, text: e instanceof Error ? e.message : String(e) })
    }
  }

  const roots = () => text.split('\n').map((s) => s.trim()).filter(Boolean)

  // saved as soon as it is flipped; back where it was if saving failed
  const flipCheckUpdate = (on: boolean) => {
    setCheckUpdate(on)
    api.saveCheckUpdate(on).catch((e) => {
      setCheckUpdate(!on)
      setMsg({ ok: false, text: e instanceof Error ? e.message : String(e) })
    })
  }

  return (
    <Card>
      <Card.Header className="d-flex align-items-center gap-2">
        <span className="me-auto">Settings</span>
        <Button
          size="sm" variant="outline-secondary" className="head-btn"
          title={open ? 'Hide the settings' : 'Show the settings'} aria-expanded={open}
          onClick={() => setOpen((o) => !o)}
        >
          <ChevronIcon open={open} />
        </Button>
      </Card.Header>
      <Collapse in={open}>
        <div>
          <Card.Body className="pt-1">
            <div className="props-head settings-head fw-semibold pt-2 pb-1 mb-2 d-flex">
              <span className="me-auto">Library folders</span>
              <span className="settings-count">{scanning ? 'scanning…' : `${tracks} tracks`}</span>
            </div>
            <Form.Control
              as="textarea" rows={3} size="sm" spellCheck={false} className="font-monospace"
              value={text} onChange={(e) => setText(e.target.value)} placeholder={'D:\\Music'}
            />
            {/* the hint at the left, the buttons at the right of the same line; the answer under them */}
            <Stack direction="horizontal" gap={2} className="mt-2">
              <Form.Text className="mt-0 me-auto">One folder per line.</Form.Text>
              <Button size="sm" variant="secondary" onClick={() => act(api.saveSettings(roots()), 'Saved, rescanning.')}>Save</Button>
              <Button size="sm" variant="outline-secondary" onClick={() => act(api.rescan(), 'Rescanning.')} disabled={scanning}>Rescan</Button>
            </Stack>
            {msg && <small className={'d-block text-end mt-1 ' + (msg.ok ? 'text-success' : 'text-danger')}>{msg.text}</small>}
            <div className="props-head settings-head settings-sep fw-semibold pt-3 pb-1 mb-2">Updates</div>
            <Form.Check
              type="switch" id="check-update" label="Check for a new version at start"
              checked={checkUpdate} onChange={(e) => flipCheckUpdate(e.target.checked)}
            />
            <DsdSettings onError={onError} applying={dsdApplying} playing={dsdPlaying} />
          </Card.Body>
        </div>
      </Collapse>
    </Card>
  )
}
