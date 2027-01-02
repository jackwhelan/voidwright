/**
 * Zero-asset procedural Web Audio SFX engine for Voidwright.
 * Strictly headless-safe (no-ops if AudioContext is unavailable).
 */

const MUTE_KEY = 'voidwright_audio_muted';

export class TacticalAudio {
  private ctx: AudioContext | null = null;
  private muted = false;

  constructor() {
    try {
      this.muted = typeof window !== 'undefined' && window.localStorage.getItem(MUTE_KEY) === '1';
    } catch {
      this.muted = false;
    }
  }

  /** Shared with the music. Null until the first tap. */
  get context(): AudioContext | null {
    return this.ctx;
  }

  isMuted(): boolean {
    return this.muted;
  }

  setMuted(m: boolean): void {
    this.muted = m;
    try {
      if (typeof window !== 'undefined') window.localStorage.setItem(MUTE_KEY, m ? '1' : '0');
    } catch {
      // Ignore storage failures
    }
  }

  toggleMute(): boolean {
    this.setMuted(!this.muted);
    return this.muted;
  }

  unlock(): void {
    if (typeof window === 'undefined') return;
    if (!this.ctx) {
      const AC = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
      if (AC) {
        try {
          this.ctx = new AC();
        } catch {
          this.ctx = null;
        }
      }
    }
    if (this.ctx && this.ctx.state === 'suspended') {
      void this.ctx.resume().catch(() => {});
    }
  }

  private tone(freq: number, endFreq: number, dur: number, type: OscillatorType, gainVal: number): void {
    if (this.muted || !this.ctx || this.ctx.state !== 'running') return;
    try {
      const now = this.ctx.currentTime;
      const osc = this.ctx.createOscillator();
      const gain = this.ctx.createGain();
      osc.type = type;
      osc.frequency.setValueAtTime(freq, now);
      osc.frequency.exponentialRampToValueAtTime(Math.max(40, endFreq), now + dur);
      gain.gain.setValueAtTime(gainVal, now);
      gain.gain.exponentialRampToValueAtTime(0.0001, now + dur);
      osc.connect(gain);
      gain.connect(this.ctx.destination);
      osc.start(now);
      osc.stop(now + dur + 0.02);
    } catch {
      // Never throw from audio cues
    }
  }

  playClick(): void { this.tone(520, 420, 0.05, 'triangle', 0.04); }
  playPing(): void { this.tone(680, 1240, 0.28, 'sine', 0.07); }
  playDock(): void { this.tone(240, 380, 0.22, 'triangle', 0.06); }
  playJumpSpool(): void { this.tone(110, 440, 0.55, 'sawtooth', 0.04); }
  playJumpArrive(): void { this.tone(360, 90, 0.4, 'sine', 0.08); }
  playLance(focus: number): void { this.tone(300 + focus * 260, 320 + focus * 280, 0.13, 'sawtooth', 0.01); }
  playShot(): void { this.tone(760, 260, 0.06, 'square', 0.018); }
  playHit(): void { this.tone(150, 60, 0.14, 'sawtooth', 0.06); }
  playHazard(): void { this.tone(220, 180, 0.16, 'square', 0.03); }
  playAlert(): void { this.tone(880, 440, 0.5, 'square', 0.05); }
}
