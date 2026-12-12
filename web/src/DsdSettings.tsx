import { useEffect, useState } from 'react'
import { Form, Spinner } from 'react-bootstrap'
import { api, DSDSettings } from './api'
import { ArrowIcon } from './icons'

interface Props {
  onError: (msg: string) => void
  applying: boolean // the server is still applying a change (state.dsdApplying)
  playing: boolean // a DSD track is heard: the LED in the heading is lit
}

// DSD → PCM, a part of the Settings card: how .dsf/.dff files become PCM on their way to the
// streamer (ADR-028). The settings live on the server in their own file; a change applies at once.
export default function DsdSettings({ onError, applying, playing }: Props) {
  const [s, setS] = useState<DSDSettings | null>(null)
  const [saving, setSaving] = useState(0) // changes sent, not yet answered

  useEffect(() => {
    api.dsd().then(setS).catch((e) => onError(String(e)))
  }, [onError])

  const save = (next: DSDSettings) => {
    const prev = s
    setS(next)
    setSaving((n) => n + 1)
    api.saveDsd(next.rate, next.gainDb)
      .catch((e) => {
        setS(prev)
        onError(e instanceof Error ? e.message : String(e))
      })
      .finally(() => setSaving((n) => n - 1))
  }

  return (
    <>
      <div className="props-head settings-head settings-sep fw-semibold pt-3 pb-1 mb-2 d-flex align-items-center gap-2 dsd-title">
        <span>DSD</span>
        <ArrowIcon />
        <span>PCM</span>
        {/* an LED: dark while no DSD is heard, green while a DSD track plays */}
        <span className={'dsd-led' + (playing ? ' on' : '')} title={playing ? 'A DSD track is playing' : 'No DSD is playing'} />
      </div>
      {s && (
        <div className="dsd-line">
          {/* selects, one line: whole kHz (44, 48, 88, 96, 176, 192) without fractions; the exact rate is in the title */}
          <span className="text-body-secondary">Rate</span>
          <Form.Select
            size="sm" className="dsd-select" aria-label="Rate" value={s.rate} title={`${s.rate} Hz`}
            onChange={(e) => save({ ...s, rate: Number(e.target.value) })}
          >
            {s.rates.map((r) => (
              <option key={r} value={r}>{Math.floor(r / 1000)} kHz</option>
            ))}
          </Form.Select>
          <span className="text-body-secondary">Gain</span>
          <Form.Select
            size="sm" className="dsd-select" aria-label="Gain" value={s.gainDb}
            onChange={(e) => save({ ...s, gainDb: Number(e.target.value) })}
          >
            {s.gains.map((g) => (
              <option key={g} value={g}>{g > 0 ? `+${g}` : g} dB</option>
            ))}
          </Form.Select>
          {/* right of the selects while a change is sent and applied (a new rate rescans the
              library and restarts the playing DSD track) */}
          {(saving > 0 || applying) && <Spinner size="sm" className="text-body-secondary" title="Applying" />}
        </div>
      )}
      <div className="form-text mt-2">
        .dsf and .dff files play converted to 24-bit PCM. +6 dB brings SACD's full level to
        full scale and may clip loud masters; 0 dB never clips. A change restarts a playing
        DSD track where it is.
      </div>
    </>
  )
}
