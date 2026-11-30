let selected='alfabeto';
const $=s=>document.querySelector(s);
const hex=n=>'0x'+(n>>>0).toString(16).padStart(8,'0');

async function api(path, body){
  const res=await fetch(path,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body||{})});
  const data=await res.json();
  if(!res.ok) throw new Error(data.erro||'Erro na requisição');
  return data;
}
function render(d){
  $('#pc').textContent=hex(d.pc||0); $('#steps').textContent=d.passos||0;
  $('#hits').textContent=d.cacheHits||0; $('#misses').textContent=d.cacheMisses||0;
  renderTerminal(d.tela||''); $('#bus').textContent=d.linhaBarramento||'Barramento ocioso';
  $('#cpuState').textContent=d.parou?'EBREAK':(d.emTratamento?'Rotina ISR':(d.executando?'Em execução':'Parado'));
  $('#statusText').textContent=d.erro?'ERRO':(d.parou?'HALT':(d.executando?'EXECUTANDO':'PRONTO'));
  $('#led').style.background=d.erro?'#ff6b35':(d.parou?'#f6c453':'#69dfb2');
  $('#key').classList.toggle('hidden',selected!=='interrupcao');
  const regs=d.registradores||[]; const box=$('#regs'); box.innerHTML='';
  for(let i=0;i<32;i++){const el=document.createElement('div');el.className='reg';el.innerHTML=`<span>x${i}</span><b>${hex(regs[i]||0)}</b>`;box.appendChild(el)}
  if(d.erro) $('#log').textContent=d.erro;
}
function renderTerminal(tela){
  const box=$('#screen');
  box.innerHTML='';
  const linhas=(tela||'').replace(/\n$/,'').split('\n');
  for(let linha=0;linha<12;linha++){
    const texto=linhas[linha]||'';
    for(let coluna=0;coluna<42;coluna++){
      const celula=document.createElement('span');
      const caractere=texto[coluna]||' ';
      celula.className='terminal-cell';
      celula.textContent=caractere;
      if(linha===0||linha===11||coluna===0||coluna===41) celula.classList.add('border');
      if(caractere===' ') celula.classList.add('empty');
      box.appendChild(celula);
    }
  }
}
async function reset(){
  try{const d=await api('/api/reset',{programa:selected,custom:$('#customCode').value});render(d);$('#log').textContent='Programa carregado: '+d.programa;}
  catch(e){$('#log').textContent=e.message}
}

document.querySelectorAll('.program').forEach(b=>b.onclick=()=>{
  document.querySelectorAll('.program').forEach(x=>x.classList.remove('active'));b.classList.add('active');selected=b.dataset.program;
  $('#step').textContent=selected==='soma'?'Somar próximo':'Step';
  $('#customBox').classList.toggle('hidden',selected!=='custom');reset();
});
$('#reset').onclick=reset;
$('#step').onclick=async()=>{try{render(await api('/api/step'));}catch(e){$('#log').textContent=e.message}};
$('#run').onclick=async()=>{
  const controls=[...document.querySelectorAll('.program,#step,#reset,#run')];
  try{
    controls.forEach(button=>button.disabled=true);
    $('#run').classList.add('busy');
    render(await api('/api/run',{limite:+$('#limit').value||10000}));
  }catch(e){$('#log').textContent=e.message}
  finally{
    controls.forEach(button=>button.disabled=false);
    $('#run').classList.remove('busy');
  }
};
$('#key').onclick=async()=>{try{render(await api('/api/key'));$('#log').textContent='Tecla i enviada ao periférico.'}catch(e){$('#log').textContent=e.message}};
reset();
