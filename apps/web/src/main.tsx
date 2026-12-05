import React,{useState,useEffect,useRef} from 'react';
import {createRoot} from 'react-dom/client';
import '@goreecloud/ui/tokens.css';
import './style.css';
type Recording={id:string;camera:string;created:string;duration_seconds:number;bytes:number;sha256:string;synthetic:boolean};
type Status={version:string;mode:string;recordings:number;live_ingestion:boolean;ai_detection:boolean};
function App(){
 const [token,setToken]=useState(''),[draft,setDraft]=useState(''),[records,setRecords]=useState<Recording[]>([]),[status,setStatus]=useState<Status|null>(null),[selected,setSelected]=useState<Recording|null>(null),[media,setMedia]=useState(''),[error,setError]=useState(''),[busy,setBusy]=useState(false),[theme,setTheme]=useState('light');
 const active=useRef<AbortController|null>(null),clip=useRef<AbortController|null>(null),blob=useRef('');
 function clearMedia(){clip.current?.abort();if(blob.current)URL.revokeObjectURL(blob.current);blob.current='';setMedia('');setSelected(null)}
 function logout(){active.current?.abort();clearMedia();setToken('');setDraft('');setRecords([]);setStatus(null);setBusy(false);setError('')}
 useEffect(()=>()=>{active.current?.abort();clip.current?.abort();if(blob.current)URL.revokeObjectURL(blob.current)},[]);
 async function load(key:string){active.current?.abort();clearMedia();const c=new AbortController();active.current=c;setBusy(true);setError('');
  try{const opts={headers:{Authorization:'Bearer '+key},signal:c.signal,cache:'no-store' as RequestCache};
   const [a,b]=await Promise.all([fetch('/api/v1/status',opts),fetch('/api/v1/recordings',opts)]);
   if(!a.ok||!b.ok)throw Error(a.status===401||b.status===401?'Access denied. Check your local token.':'Recording store is unavailable.');
   const st:Status=await a.json(),rs:Recording[]=await b.json();if(c.signal.aborted)return;
   setStatus(st);setRecords(rs);setToken(key);setDraft('');
  }catch(e){if(!c.signal.aborted){setError(e instanceof Error?e.message:'Unable to connect');setStatus(null);setRecords([]);setToken('')}}
  finally{if(!c.signal.aborted)setBusy(false)}
 }
 async function play(r:Recording){clearMedia();const c=new AbortController();clip.current=c;setSelected(r);setError('');
  try{const res=await fetch('/api/v1/media/'+r.id,{headers:{Authorization:'Bearer '+token},signal:c.signal,cache:'no-store'});if(!res.ok)throw Error('Recording unavailable or access denied.');
   const data=await res.blob();if(c.signal.aborted)return;if(data.size!==r.bytes||data.size>16*1024*1024)throw Error('Unexpected clip size.');
   blob.current=URL.createObjectURL(data);setMedia(blob.current)
  }catch(e){if(!c.signal.aborted)setError(e instanceof Error?e.message:'Playback failed')}
 }
 return <div className="gc-app shell" data-gc-theme={theme}><header><a className="brand" href="/" aria-label="GoreeCloud Cameras home"><span className="mark" aria-hidden="true">◉</span><span>GoreeCloud <strong>Cameras</strong></span></a><div className="header-actions"><span className="mode">Development preview</span><button onClick={()=>setTheme(theme==='light'?'dark':'light')} aria-label="Toggle appearance">{theme==='light'?'Dark':'Light'}</button>{token&&<button onClick={logout}>Sign out</button>}</div></header>
 <main><section className="intro"><p className="eyebrow">LOCAL NVR · SYNTHETIC FIXTURE</p><h1>Recording workspace</h1><p>Review verified test clips from your local recorder. Live cameras and AI are not connected in this preview.</p></section>
 {!token?<section className="login"><h2>Connect to your recorder</h2><p>Enter the token set on the local server. It stays in this browser tab’s memory and is cleared on sign-out.</p><form onSubmit={e=>{e.preventDefault();void load(draft)}}><label htmlFor="token">Local access token</label><input id="token" type="password" value={draft} onChange={e=>setDraft(e.target.value)} autoComplete="off" required minLength={32}/><button className="primary" disabled={busy||draft.length<32}>{busy?'Connecting…':'Connect'}</button></form></section>:<><section className="overview" aria-label="Recorder status"><div><small>Recorder</small><strong>{status?.mode==='synthetic-only'?'Fixture only':'Unknown'}</strong></div><div><small>Verified recordings</small><strong>{records.length}</strong></div><div><small>Live ingestion</small><strong>{status?.live_ingestion?'Enabled':'Not available'}</strong></div><button onClick={()=>void load(token)} disabled={busy}>{busy?'Refreshing…':'Refresh'}</button></section><section className="workspace"><div className="player"><div className="section-head"><h2>Playback</h2><span>Recorded · not live</span></div><div className="screen">{media?<video controls src={media} aria-label="Synthetic recording playback" onError={()=>setError('This browser could not decode the recording.')}/>:<div className="placeholder"><span aria-hidden="true">▷</span><p>{selected?'Loading clip…':'Select a recording to play'}</p></div>}</div>{selected&&<p className="clip-info">{new Date(selected.created).toLocaleString()} · {selected.duration_seconds}s · {Math.round(selected.bytes/1024)} KiB · Synthetic</p>}</div><aside className="library"><div className="section-head"><h2>Recordings</h2><span>{records.length}</span></div>{records.length===0?<p>No test recordings. Use the local CLI fixture-record command, then refresh.</p>:<ul>{records.map(r=><li key={r.id}><button className={selected?.id===r.id?'chosen':''} aria-pressed={selected?.id===r.id} onClick={()=>void play(r)}><span><strong>Synthetic test camera</strong><small>{new Date(r.created).toLocaleString()}</small></span><span>{r.duration_seconds}s</span></button></li>)}</ul>}</aside></section></>}
 {error&&<p role="alert" className="error">{error}</p>}<footer>GoreeCloud Cameras · {status?.version??'Development preview'} · Loopback access only</footer></main></div>
}
createRoot(document.getElementById('root')!).render(<App/>);
