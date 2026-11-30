<script lang="ts">
 import {onMount} from 'svelte';
 import {goto} from '$app/navigation';
 import {page} from '$app/stores';
 import {api,setCSRF,stamp,type Row} from '$lib/api';
 import type {PanelData} from './+layout';
 type RouteStop = {kind:'machine';machine:string;labels:string[]} | {kind:'hosted';run:string;enabled?:boolean};
 function finiteNumber(value: unknown): number {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return value;
  }
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value);
    if (Number.isFinite(parsed)) {
      return parsed;
    }
  }
  return 0;
 }
 export let data: PanelData = {};
 let auth: Row = data.auth ?? {};
 let state: Row = data.state ?? {};
 let settings: Row = data.settings ?? {};
 let loadError = data.loadError ?? '';
 let sessionReady = false;
 function takeLoad(loaded: PanelData) {
  if (sessionReady) {
    return;
  }
  if (typeof loaded.loadError === 'string' && loaded.loadError !== '') {
    loadError = loaded.loadError;
  }
  if (!loaded.auth || typeof loaded.auth.authenticated !== 'boolean') {
    return;
  }
  sessionReady = true;
  auth = loaded.auth;
  state = loaded.state ?? {};
  settings = loaded.settings ?? {};
  if (typeof loaded.loadError !== 'string' || loaded.loadError === '') {
    loadError = '';
  }
 }
 $: takeLoad(data);
 let events: EventSource | undefined;
 let audit:Row[]=[];let search='';let busy=false;let error='';let success='';let live=false;let afterElevation:(()=>Promise<void>)|null=null;let showOTP=false;let confirmText='';let confirmRun:(()=>void)|null=null;let updateFor='';let updateURL='';let successTimer=0;
 let email='';let password='';let otp='';let code='';let loginMode='';let elevatedPassword='';let elevatedOTP='';let elevation=false;let editor:Row={};let form='';let editID='';let json='';let enrollment:Row|null=null;let appID='';let appKey='';let webhookSecret='';let groupName='Fleet';let groupOrganization='';let groupRepos:number[]=[];let sshHost='';let sshUser='';let sshKey='';let rootPassword='';let fingerprint='';let machineName='';let backupRetention=30;let backupInterval=24;let backupPassword='';let backupAccess='';let backupSecret='';let backupEndpoint='';let backupBucket='';let recoveryCodes:string[]=[];let totpSecret='';let migrationPreview:Row|null=null;let workflowID='';let jobID='';let migrationLabels='self-hosted,linux,x64';let migrationRoute='';let logs='';let selectedInstallation=0;let routeName='Ordem principal';let routeStops:RouteStop[]=[];let selectedRoute='';let routeMachine='';let hostedLabel='ubuntu-latest';let pastedWorkflow='';let pastedJob='';let pastedJobs:Row[]=[];let pastedAfter='';let agentCommand='';let giteaName='fleet-1';let giteaToken='';let giteaLabels='ubuntu-latest,linux';let giteaVersion='';let giteaShaAmd64='';let giteaShaArm64='';let giteaMachine='';const routeLine='runs-on: ${{ fromJSON(needs.fleet.outputs.runner) }}';
 const pages:{key:string;label:string;href:string}[]=[
  {key:'overview',label:'Visão geral',href:'/'},
  {key:'repositories',label:'Repositórios',href:'/repositorios'},
  {key:'workflows',label:'Migração',href:'/migracao'},
  {key:'machines',label:'Máquinas',href:'/maquinas'},
  {key:'pools',label:'Conjuntos',href:'/conjuntos'},
  {key:'jobs',label:'Execuções',href:'/execucoes'},
  {key:'alerts',label:'Alertas',href:'/alertas'},
  {key:'audit',label:'Auditoria',href:'/auditoria'},
  {key:'settings',label:'Configurações',href:'/configuracoes'}
 ];
 const keyByHref:Record<string,string>=Object.fromEntries(pages.map((item)=>[item.href,item.key]));
 const legacyAba:Record<string,string>={overview:'/',repositories:'/repositorios',workflows:'/migracao',machines:'/maquinas',pools:'/conjuntos',jobs:'/execucoes',alerts:'/alertas',audit:'/auditoria',settings:'/configuracoes'};
 let tab='overview';
 let known=true;
 let routed='';
 $: tab=keyByHref[$page.url.pathname]??'';
 $: known=$page.url.pathname in keyByHref;
 $: if ($page.url.pathname!==routed) { routed=$page.url.pathname; search=''; }
 const intro:Record<string,string>={overview:'O que está no ar e qual é o próximo passo.',repositories:'O que a GitHub App enxerga.',workflows:'A ordem que o trabalho consulta e o YAML já ajustado.',machines:'Onde o runner está instalado.',pools:'Quais máquinas podem receber o trabalho de cada repositório.',jobs:'Execuções vistas no GitHub.',alerts:'O que precisa de atenção.',audit:'Quem fez, de onde e como.',settings:'GitHub, Gitea, conta, retenção e cópia de segurança.'};
 function archLabel(arch:unknown){if(arch==='amd64')return 'Linux x64';if(arch==='arm64')return 'Linux ARM64';return String(arch||'');}
 const rows=(kind:string):Row[]=>state[kind]||[];
 function listOf(current: Row, kind: string): Row[] {
  const value = current[kind];
  if (!Array.isArray(value)) {
    return [];
  }
  const items: Row[] = [];
  for (const item of value) {
    if (isRecord(item)) {
      items.push(item);
    }
  }
  return items;
 }
 function matchesSearch(item: Row, query: string): boolean {
  return searchText(item).toLowerCase().includes(query.toLowerCase());
 }
 function countActive(current: Row): number {
  let count = 0;
  for (const instance of listOf(current, 'instances')) {
    if (instance.state !== 'removed' && instance.state !== 'failed') {
      count += 1;
    }
  }
  return count;
 }
 function countsByPool(current: Row): Record<string, number> {
  const counts: Record<string, number> = {};
  for (const instance of listOf(current, 'instances')) {
    if (instance.state === 'removed' || instance.state === 'failed') {
      continue;
    }
    const key = String(instance.pool ?? '');
    counts[key] = (counts[key] ?? 0) + 1;
  }
  return counts;
 }
 function previewSpots(current: Row): { counts: Record<string, number>; launches: Row[] } {
  const counts: Record<string, number> = {};
  const grouped = new Map<string, Row[]>();
  for (const launch of listOf(current, 'spot_launch')) {
    const key = String(launch.pool ?? '');
    counts[key] = (counts[key] ?? 0) + 1;
    const list = grouped.get(key) ?? [];
    if (list.length < 3) {
      list.push(launch);
      grouped.set(key, list);
    }
  }
  const launches: Row[] = [];
  for (const list of grouped.values()) {
    for (const launch of list) {
      launches.push(launch);
    }
  }
  return { counts, launches };
 }
 let allMachine: Row[] = [];
 let viewMachine: Row[] = [];
 let allPool: Row[] = [];
 let allInstallation: Row[] = [];
 let allScan: Row[] = [];
 let allRunner: Row[] = [];
 let allGroup: Row[] = [];
 let allRepository: Row[] = [];
 let viewRepository: Row[] = [];
 let allWorkflow: Row[] = [];
 let viewWorkflow: Row[] = [];
 let allJob: Row[] = [];
 let viewJob: Row[] = [];
 let allAlert: Row[] = [];
 let allInstance: Row[] = [];
 let viewInstance: Row[] = [];
 let allRoute: Row[] = [];
 let allGitea: Row[] = [];
 let allBackup: Row[] = [];
 let localMachine: Row[] = [];
 let privateRepository: Row[] = [];
 let spotPreview: Row[] = [];
 let activeByPool: Record<string, number> = {};
 let spotCount: Record<string, number> = {};
 let arrivedMachines: Row[] = [];
 let openAlerts = 0;
 let onlineMachines = 0;
 let queuedJobs = 0;
 let activeReservations = 0;
 let machineCount = 0;
 let repositoryCount = 0;
 let offlineSummary = '';
 let noMachine = true;
 let hasMachine = false;
 let noOnline = true;
 let noRoute = true;
 let noRunner = true;
 let noRepository = true;
 let noWorkflow = true;
 let noPool = true;
 let noInstance = true;
 let noJob = true;
 let noAlert = true;
 let noInstallation = true;
 let noGitea = true;
 let noLocalMachine = true;
 let noPrivateRepository = true;
 let noArrived = true;
 $: allMachine = listOf(state, 'machine');
 $: viewMachine = listOf(state, 'machine').filter((machine) => matchesSearch(machine, search));
 $: allPool = listOf(state, 'pool');
 $: allInstallation = listOf(state, 'installation');
 $: allScan = listOf(state, 'scan');
 $: allRunner = listOf(state, 'runner');
 $: allGroup = listOf(state, 'group');
 $: allRepository = listOf(state, 'repository');
 $: viewRepository = listOf(state, 'repository').filter((repo) => matchesSearch(repo, search));
 $: allWorkflow = listOf(state, 'workflow');
 $: viewWorkflow = listOf(state, 'workflow').filter((workflow) => matchesSearch(workflow, search));
 $: allJob = listOf(state, 'job');
 $: viewJob = listOf(state, 'job').filter((job) => matchesSearch(job, search));
 $: allAlert = listOf(state, 'alert');
 $: allInstance = listOf(state, 'instances');
 $: viewInstance = allInstance.slice(0, 30);
 $: allRoute = listOf(state, 'route');
 $: allGitea = listOf(state, 'gitea_runner');
 $: allBackup = listOf(state, 'backup');
 $: localMachine = allMachine.filter((machine) => !machine.cloud_provider);
 $: privateRepository = allRepository.filter((repo) => repo.installation === Number(selectedInstallation) && repo.private);
 $: activeByPool = countsByPool(state);
 $: spotCount = previewSpots(state).counts;
 $: spotPreview = previewSpots(state).launches;
 $: openAlerts = allAlert.filter((alert) => !alert.acknowledged).length;
 $: onlineMachines = allMachine.filter((machine) => machine.state === 'online').length;
 $: queuedJobs = allJob.filter((job) => job.status === 'queued').length;
 $: activeReservations = countActive(state);
 $: machineCount = allMachine.length;
 $: repositoryCount = allRepository.length;
 $: noMachine = allMachine.length === 0;
 $: hasMachine = allMachine.length > 0;
 $: noOnline = onlineMachines === 0;
 $: noRoute = allRoute.length === 0;
 $: noRunner = allRunner.length === 0 && allGroup.length === 0;
 $: noRepository = allRepository.length === 0;
 $: noWorkflow = allWorkflow.length === 0;
 $: noPool = allPool.length === 0;
 $: noInstance = allInstance.length === 0;
 $: noJob = allJob.length === 0;
 $: noAlert = allAlert.length === 0;
 $: noInstallation = allInstallation.length === 0;
 $: noGitea = allGitea.length === 0;
 $: noLocalMachine = localMachine.length === 0;
 $: noPrivateRepository = privateRepository.length === 0;
 const duration=(j:Row)=>j.started_at&&j.completed_at?Math.round((Date.parse(j.completed_at)-Date.parse(j.started_at))/1000)+'s':'—';
 function explain(message:string){const known:Record<string,string>={'try later':'Espere um pouco e tente de novo.','invalid credentials':'Senha incorreta.','invalid setup code':'Código inválido ou vencido.','setup already completed':'O administrador já existe. Entre com e-mail e senha.','email and password (12+ characters) required':'Use um e-mail e uma senha com 12 caracteres ou mais.','authentication required':'Entre de novo.','session expired':'A sessão expirou. Entre de novo.','CSRF token required':'Recarregue a página e tente de novo.','origin denied':'Abra o painel pelo endereço em que ele foi iniciado.','invalid workflow':'Esse fluxo não é um YAML válido.','workflow required':'Cole o fluxo.','route required':'Salve ou selecione uma ordem.','route not found':'Ordem não encontrada.','machine not found':'Máquina não encontrada.','invalid limits':'Os limites não são válidos. Vagas de 1 a 100, memória a partir de 512 MB e disco a partir de 1024 MB.','invalid timezone':'Fuso horário inválido. Use um nome como UTC ou America/Sao_Paulo.','not found':'Não encontrado.','unknown machine':'Escolha uma máquina cadastrada.','pool: invalid limits or missing fields':'Faltam nome, máquina, etiquetas ou limites válidos.','image must be pinned by sha256 digest':'A imagem do container precisa do SHA256.','service pool requires a runner version and both architecture checksums':'Informe a versão do actions/runner e os dois SHA256.','trusted workloads must be explicitly acknowledged':'Marque que este conjunto só executa código que você confia.','active organization pools require an explicit runner group':'Conjunto de organização ativo precisa do grupo de runners.','repository runners do not use organization runner groups':'Conjunto de repositório não usa grupo.','invalid or expired TOTP':'Código do autenticador inválido ou vencido.','valid RSA PEM, App ID and strong webhook secret required':'Identificador da App, chave PEM e segredo dos eventos com 24 caracteres ou mais.','password 12+, interval and retention required':'A senha do backup precisa ter 12 caracteres ou mais.','HTTPS webhook required':'O endereço de alertas precisa ser HTTPS.','HTTPS S3 endpoint required':'O endereço da cópia precisa ser HTTPS.','configure backups first':'Configure a cópia antes de executar.','drain instances before deleting pool':'Drene as instâncias antes de excluir o conjunto.','explicit self-hosted label required':'A troca permanente precisa da etiqueta self-hosted.','complex destination':'Esse trabalho não entra neste ajuste: matriz, needs, grupo ou fluxo reutilizável.','doctor not ready':'A máquina ainda não passou na verificação.','machine is not connected':'A máquina não conectou. A verificação não foi enviada.','active job must finish before removal':'Espere o trabalho em andamento terminar antes de remover.','runners must be removed before the agent':'Remova o registro do runner antes de tirar o agente.','machine cannot be paused':'Essa máquina não pode ser pausada.','machine is not paused':'A máquina não está pausada.','removal already started':'A remoção já começou.','revoked identity cannot resume':'Uma máquina revogada não volta a receber trabalho.','gitea instance must be https':'A instância Gitea precisa ser um endereço HTTPS, sem usuário na URL.','invalid gitea registration':'Confira nome, etiquetas, versão, SHA256 e o token de registro.','invalid gitea labels':'Use nomes de etiqueta simples. O Fleet acrescenta :host.','invalid gitea checksum':'Cada SHA256 precisa ter 64 caracteres hexadecimais.','invalid gitea runner version':'A versão do gitea-runner é três números, como 6.0.1.','unsupported architecture':'A arquitetura desta máquina não tem pacote do gitea-runner.','origin is not allowed':'O painel precisa de um endereço HTTPS, ou localhost, para mostrar o comando.','panel origin is not allowed':'O painel precisa de um endereço HTTPS para criar a App.'};return known[message]||message}
 async function run(fn:()=>Promise<void>){busy=true;error='';success='';try{await fn()}catch(e){const message=e instanceof Error?e.message:String(e);if(message==='reauthentication required'){afterElevation=fn;elevation=true;return}error=explain(message)}finally{busy=false}}
 async function reload(){state=await api('/state');settings=await api('/settings');}
 function openEvents(): () => void {
  if (events) {
    const current = events;
    return () => {
      current.close();
      if (events === current) {
        events = undefined;
      }
    };
  }
  const source = new EventSource('/api/events');
  events = source;
  source.addEventListener('state', (event: Event) => {
    if (!(event instanceof MessageEvent) || typeof event.data !== 'string') {
      return;
    }
    let parsed: unknown;
    try {
      parsed = JSON.parse(event.data);
    } catch {
      live = false;
      return;
    }
    if (!isRecord(parsed)) {
      return;
    }
    state = parsed;
    live = true;
  });
  source.onerror = () => {
    live = false;
  };
  return () => {
    source.close();
    if (events === source) {
      events = undefined;
    }
  };
 }
 async function start() {
  const status = await api('/auth/status');
  if (!isRecord(status)) {
    throw new Error('Não consegui confirmar a sessão.');
  }
  auth = status;
  sessionReady = true;
  setCSRF(typeof status.csrf === 'string' ? status.csrf : '');
  if (status.authenticated !== true) {
    loadError = '';
    return;
  }
  await reload();
  loadError = '';
  return openEvents();
 }
 $: if (success) {
  clearTimeout(successTimer);
  const message = success;
  successTimer = window.setTimeout(() => {
    if (success === message) success = '';
  }, 4000);
 }
 let auditSeen=false;
 $: if (tab!=='audit') auditSeen=false;
 $: if (auth.authenticated && tab==='audit' && !auditSeen) { auditSeen=true; void run(async()=>{ audit=await api('/audit'); }); }
 onMount(()=>{let dispose:(()=>void)|undefined;run(async()=>{const params=new URLSearchParams(location.search);const aba=params.get('aba')||'';if(params.has('aba')){params.delete('aba');const query=params.toString();await goto((legacyAba[aba]||'/')+(query?'?'+query:''),{replaceState:true})}dispose=await start();if(params.get('github')==='connected')success='GitHub conectado. Instale a App na conta ou na organização e atualize as instalações.';if(params.get('github')==='error')error='A conexão com o GitHub não foi concluída. Tente de novo.'});return ()=>{clearTimeout(successTimer);dispose?.()}});
 async function login(){await run(async()=>{if(auth.setup_required&&loginMode!=='recover'){await api('/auth/setup','POST',{code,email,password});auth.setup_required=false;success='Administrador criado. Entre de novo.';return}if(loginMode==='recover'){await api('/auth/recover','POST',{code,password});loginMode='';success='Senha redefinida. Entre de novo.';return}const v=await api('/auth/login','POST',{email,password,otp});setCSRF(v.csrf);password='';otp='';await start()})}
 async function confirmPassword(){const next=afterElevation;let accepted=false;await run(async()=>{await api('/auth/reauth','POST',{password:elevatedPassword,otp:elevatedOTP});elevatedPassword='';elevatedOTP='';elevation=false;accepted=true});if(accepted&&next){afterElevation=null;await run(next)}}
 function openForm(kind:string,item?:Row){form=kind;editID=item?.id||'';const data=kind==='pool'?item||{name:'Compilações Linux',installation:selectedInstallation||rows('installation')[0]?.id||0,scope:'org',target:'',group:'',labels:['self-hosted','linux','x64'],arch:'amd64',image:'',execution:'service',runner_version:'',runner_sha256_amd64:'',runner_sha256_arm64:'',machines:localMachineIDs(),min:0,max:2,weight:1,cpu:1,memory_mb:2048,disk_mb:4096,enabled:false,trusted:false,docker_sidecar:false,docker_image:'',spot:null}:item?{name:item.name,max_slots:item.max_slots,cpu:item.cpu,memory_mb:item.memory_mb,disk_mb:item.disk_mb,shared:item.shared,timezone:item.timezone,start_hour:item.start_hour,end_hour:item.end_hour}:{};editor=JSON.parse(JSON.stringify(data));if(kind==='pool'&&!editor.execution)editor.execution='container';json=JSON.stringify(editor,null,2)}
 function toggleSpot(){if(editor.spot){editor.spot=null;return}editor.spot={region:'us-east-1',image_id:'ami-',image_mode:'bootstrap',subnet_ids:[],security_group_ids:[],instance_profile:'',spot_instance_types:['m7i.large'],on_demand_instance_types:[],slots_per_machine:1,max_machines:4,idle_minutes:10,root_volume_gib:40,fallback_after_seconds:0}}
 async function saveForm(){await run(async()=>{const machine=form==='machine';const v=machine?{name:editor.name,max_slots:finiteNumber(editor.max_slots),cpu:finiteNumber(editor.cpu),memory_mb:finiteNumber(editor.memory_mb),disk_mb:finiteNumber(editor.disk_mb),shared:editor.shared===true,timezone:typeof editor.timezone==='string'?editor.timezone:'',start_hour:finiteNumber(editor.start_hour),end_hour:finiteNumber(editor.end_hour)}:editor;await api(form==='pool'?'/pools'+(editID?'/'+editID:''):'/machines/'+editID,editID?'PUT':'POST',v);form='';await reload();success=machine?'Configuração salva. Se a máquina está no ar, ela recebe os limites agora.':'Configuração salva.'})}
 async function action(path:string,body?:unknown){await run(async()=>{await api(path,'POST',body);await reload();if(path.endsWith('/update')){updateFor='';updateURL='';success='Atualização do agente solicitada. Vagas, CPU e memória não mudam por aqui.'}else{success='Operação solicitada.'}})}
 let enrollmentSeen: string[] = [];
 function unseenMachines(current: Row, seenIds: string[]): Row[] {
  const seen = new Set(seenIds);
  return listOf(current, 'machine').filter((machine) => !seen.has(String(machine.id)));
 }
 $: arrivedMachines = unseenMachines(state, enrollmentSeen);
 $: noArrived = arrivedMachines.length === 0;
 $: offlineSummary = allMachine.map((machine) => String(machine.name || '') + ' está ' + labelOf(machine.state).toLowerCase()).join('. ');
 async function newCode() {
  enrollmentSeen = rows('machine').map((machine) => String(machine.id));
  await run(async () => {
    enrollment = await api('/enrollment', 'POST', {});
    form = 'enrollment';
  });
 }
 function labelOf(value:unknown){const names:Record<string,string>={online:'No ar',offline:'Sem contato',draining:'Drenando',revoked:'Revogada',queued:'Na fila',in_progress:'Em execução',completed:'Concluído',success:'Sucesso',failure:'Falhou',failed:'Falhou',cancelled:'Cancelado',canceled:'Cancelado',pending:'Pendente',removed:'Removida',running:'Em andamento',paused:'Pausado',removing:'Removendo',idle:'Ocioso',partial:'Parcial',enrolling:'Cadastrando',terminated:'Encerrada',terminating:'Encerrando',waiting:'Aguardando',cleaned:'Limpa',provisioning:'Provisionando',reserved:'Reservada',migration:'Ajustável','self-hosted':'Na própria máquina',group:'Grupo',matrix:'Matriz',unresolved:'Não resolvido',org:'Organização',repo:'Repositório',spot:'Spot','on-demand':'Sob demanda'};const text=String(value||'');return names[text]||text}
 function auditCopy(action: string) {
  const known: Record<string, { title: string; how: string }> = {
    login: { title: 'Entrou no painel', how: 'E-mail e senha' },
    'admin.create': { title: 'Criou o administrador', how: 'Código de uso único no servidor' },
    'admin.reset': { title: 'Redefiniu a senha', how: 'Código de recuperação' },
    'recovery.create': { title: 'Gerou um código de recuperação', how: 'Linha de comando neste servidor' },
    'totp.enable': { title: 'Ativou o autenticador', how: 'Código do aplicativo autenticador' },
    'settings.update': { title: 'Salvou as preferências', how: 'Formulário do painel' },
    'github.configure': { title: 'Configurou a GitHub App', how: 'Identificador, chave e segredo no painel' },
    'github.group.create': { title: 'Criou um grupo restrito', how: 'Repositórios escolhidos no painel' },
    'machine.enrollment.create': { title: 'Gerou um código de cadastro', how: 'Código de uso único, fora do comando' },
    'machine.create': { title: 'Cadastrou uma máquina', how: 'Instalador baixado do painel' },
    'machine.update': { title: 'Alterou a máquina', how: 'Formulário do painel' },
    'machine.revoke': { title: 'Revogou a máquina', how: 'Confirmação no painel' },
    'machine.paused': { title: 'Pausou a máquina', how: 'Pedido no painel, sem apagar o registro' },
    'machine.draining': { title: 'Começou a drenar a máquina', how: 'Pedido no painel, sem apagar o registro' },
    'machine.online': { title: 'Voltou a receber trabalho', how: 'Pedido no painel' },
    'machine.remove': { title: 'Removeu o registro do runner', how: 'Confirmação no painel, sem trabalho em andamento' },
    'machine.agent.remove': { title: 'Mostrou o comando para remover o agente', how: 'Confirmação no painel' },
    'github.manifest.start': { title: 'Começou a conexão com o GitHub', how: 'Fluxo de manifesto, sem colar a chave' },
    'github.manifest': { title: 'Concluiu a conexão com o GitHub', how: 'Retorno autorizado do GitHub' },
    'gitea.configure': { title: 'Salvou a instância Gitea', how: 'Endereço HTTPS no painel' },
    'gitea.register': { title: 'Pediu a inscrição de um runner Gitea', how: 'Token de registro usado uma vez' },
    'gitea.remove': { title: 'Pediu a remoção de um runner Gitea', how: 'Confirmação no painel' },
    'pool.save': { title: 'Salvou um conjunto', how: 'Formulário do painel' },
    'pool.delete': { title: 'Apagou um conjunto', how: 'Confirmação no painel' },
    'route.save': { title: 'Salvou uma ordem', how: 'Formulário do painel' },
    'route.delete': { title: 'Apagou uma ordem', how: 'Confirmação no painel' },
    'backup.configure': { title: 'Configurou a cópia', how: 'Endereço e senha no painel' },
    'backup.run': { title: 'Executou a cópia', how: 'Agendador' },
    'runner.detach': { title: 'Soltou o runner', how: 'Agendador' },
    'bootstrap.ssh': { title: 'Instalou o agente por SSH', how: 'SSH em endereço privado' },
    'migration.pr': { title: 'Abriu um pedido de alteração', how: 'Alteração enviada ao GitHub' },
    'agent.update': { title: 'Pediu atualização do agente', how: 'Versão assinada' },
  };
  const found = known[action];
  if (found) {
    return found;
  }
  return { title: action, how: 'Sem descrição registrada' };
 }
 function specificTarget(target: string) {
  const generic = ['machine', 'session', 'admin', 'settings', 'app', 'backup'];
  if (generic.includes(target)) {
    return '';
  }
  return target;
 }
 function auditTitle(entry: Row) {
  const action = String(entry.action || '');
  const copy = auditCopy(action);
  const target = specificTarget(String(entry.target || ''));
  if (target === '' || action === 'bootstrap.ssh') {
    return copy.title;
  }
  return copy.title + ' · ' + target;
 }
 function auditWho(actor: string) {
  if (actor === 'admin') {
    return auth.email ? String(auth.email) : 'Administrador';
  }
  const names: Record<string, string> = {
    setup: 'Configuração inicial',
    'local-cli': 'Linha de comando',
    scheduler: 'Agendador',
    enrollment: 'Instalador',
    recovery: 'Recuperação de acesso',
  };
  const name = names[actor];
  if (name) {
    return name;
  }
  return actor || 'Não registrado';
 }
 function auditWhere(entry: Row) {
  const action = String(entry.action || '');
  const actor = String(entry.actor || '');
  if (action === 'bootstrap.ssh') {
    return String(entry.target || 'Endereço privado');
  }
  if (action === 'migration.pr') {
    return 'GitHub · ' + String(entry.target || 'repositório');
  }
  const places: Record<string, string> = {
    admin: 'Painel',
    recovery: 'Painel',
    setup: 'Este servidor',
    'local-cli': 'Este servidor',
    scheduler: 'Este servidor',
    enrollment: 'Máquina cadastrada',
  };
  const place = places[actor];
  if (place) {
    return place;
  }
  return 'Origem não registrada';
 }
 function auditHow(entry: Row) {
  return auditCopy(String(entry.action || '')).how;
 }
 function auditOutcome(result: string) {
  if (result === 'success') {
    return { label: 'Concluído', tone: 'good', note: '' };
  }
  if (result === 'failed' || result === 'failure') {
    return { label: 'Falhou', tone: 'bad', note: '' };
  }
  if (result === 'installed') {
    return { label: 'Instalado', tone: 'good', note: '' };
  }
  if (result === 'sessions invalidated') {
    return { label: 'Sessões encerradas', tone: 'warn', note: '' };
  }
  if (result === 'success; reservations preserved') {
    return { label: 'Concluído', tone: 'good', note: 'As reservas em andamento foram mantidas.' };
  }
  if (result === 'selected repositories only') {
    return { label: 'Concluído', tone: 'good', note: 'Só os repositórios escolhidos.' };
  }
  if (result === 'scheduled signed release') {
    return { label: 'Agendado', tone: 'good', note: 'Versão assinada.' };
  }
  if (result.startsWith('created ')) {
    return { label: 'Aberto', tone: 'good', note: result.slice('created '.length) };
  }
  if (result) {
    return { label: labelOf(result), tone: '', note: '' };
  }
  return { label: 'Sem resultado', tone: '', note: '' };
 }
 function ask(text:string,action:()=>Promise<void>){error='';confirmText=text;confirmRun=()=>{confirmText='';confirmRun=null;void run(action)}}
 function toggleMachine(id:string){const current=Array.isArray(editor.machines)?editor.machines.slice():[];const at=current.indexOf(id);if(at>=0)current.splice(at,1);else current.push(id);editor.machines=current}
 function toggleRepo(id:number){const current=groupRepos.slice();const at=current.indexOf(id);if(at>=0)current.splice(at,1);else current.push(id);groupRepos=current}
 function migrationBlock(job:Row){if(job.status==='matrix')return 'Matriz não entra neste ajuste.';if(job.group)return 'Grupo de runners não entra neste ajuste.';if(job.status==='unresolved')return 'O destino desse trabalho ainda não está resolvido.';return ''}

 function searchText(value: unknown): string {
  if (value == null) {
    return '';
  }
  if (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') {
    return String(value);
  }
  if (Array.isArray(value)) {
    const parts: string[] = [];
    for (const item of value) {
      parts.push(searchText(item));
    }
    return parts.join(' ');
  }
  if (typeof value === 'object') {
    const hidden = new Set(['token', 'code', 'secret', 'password', 'private_key', 'csrf', 'hash', 'webhook_secret', 'recovery', 'totp']);
    const parts: string[] = [];
    for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
      if (hidden.has(key)) {
        continue;
      }
      parts.push(searchText(item));
    }
    return parts.join(' ');
  }
  return '';
 }
 function localMachineIDs() {
  const ids: string[] = [];
  for (const machine of rows('machine')) {
    if (!machine.cloud_provider && typeof machine.id === 'string') {
      ids.push(machine.id);
    }
  }
  if (ids.length === 1) {
    return ids;
  }
  return [];
 }
 function namesOf(record: Row, key: string) {
  const data = record.data;
  if (!data || typeof data !== 'object') {
    return [] as string[];
  }
  const items = (data as Record<string, unknown>)[key];
  if (!Array.isArray(items)) {
    return [] as string[];
  }
  const names: string[] = [];
  for (const item of items) {
    if (!item || typeof item !== 'object') {
      continue;
    }
    const name = (item as Row).name;
    if (typeof name === 'string' && name.length > 0) {
      names.push(name);
    }
  }
  return names;
 }
 async function scan(){await action('/github/scan',{installation:Number(selectedInstallation)})}
 function splitLabels(value: string) {
  const labels: string[] = [];
  for (const part of value.split(',')) {
    const label = part.trim();
    if (label.length > 0) {
      labels.push(label);
    }
  }
  return labels;
 }
 function migrationPayload(sha: string, create: boolean) {
  const payload: Record<string, unknown> = {workflow: workflowID, job: jobID, labels: splitLabels(migrationLabels), sha, create_pr: create};
  if (migrationRoute) {
    payload.route = migrationRoute;
  }
  return payload;
 }
 async function previewMigration(w: Row, j: Row) {
  workflowID = w.id;
  jobID = j.id;
  migrationRoute = selectedRoute;
  await run(async () => {
    migrationPreview = await api('/github/migration', 'POST', migrationPayload(String(w.sha || ''), false));
    form = 'migration';
  });
 }
 async function createPR() {
  const w = rows('workflow').find(x => x.id === workflowID);
  await run(async () => {
    const v = await api('/github/migration', 'POST', migrationPayload(String(w?.sha || ''), true));
    success = 'Pedido criado: ' + v.url;
    form = '';
  });
 }
 function isRecord(value: unknown): value is Row {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
 }
 function asStops(value: unknown): RouteStop[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const stops: RouteStop[] = [];
  for (const item of value) {
    if (!isRecord(item)) {
      continue;
    }
    if (item.kind === 'machine' && typeof item.machine === 'string') {
      const labels: string[] = [];
      if (Array.isArray(item.labels)) {
        for (const label of item.labels) {
          if (typeof label === 'string' && label.length > 0) {
            labels.push(label);
          }
        }
      }
      stops.push({kind: 'machine', machine: item.machine, labels});
      continue;
    }
    if (item.kind === 'hosted' && typeof item.run === 'string') {
      const hosted: RouteStop = {kind: 'hosted', run: item.run};
      if (item.enabled === false) {
        hosted.enabled = false;
      }
      stops.push(hosted);
    }
  }
  return stops;
 }
 function labelsForMachine(id: string) {
  for (const pool of rows('pool')) {
    if (!Array.isArray(pool.machines) || !Array.isArray(pool.labels)) {
      continue;
    }
    let listed = false;
    for (const machineID of pool.machines) {
      if (machineID === id) {
        listed = true;
        break;
      }
    }
    if (!listed) {
      continue;
    }
    const clean: string[] = [];
    for (const label of pool.labels) {
      if (typeof label === 'string' && label.length > 0) {
        clean.push(label);
      }
    }
    if (clean.length > 0) {
      return clean;
    }
  }
  return ['self-hosted', 'linux'];
 }
 function routeMachineName(id: string) {
  for (const machine of rows('machine')) {
    if (machine.id === id) {
      return String(machine.name || id);
    }
  }
  return id;
 }
 function addMachineStop() {
  error = '';
  if (!routeMachine) {
    error = 'Escolha uma máquina.';
    return;
  }
  for (const stop of routeStops) {
    if (stop.kind === 'machine' && stop.machine === routeMachine) {
      error = 'Essa máquina já está na ordem.';
      return;
    }
  }
  const stop: RouteStop = {kind: 'machine', machine: routeMachine, labels: labelsForMachine(routeMachine)};
  const next = routeStops.slice();
  const hostedAt = next.findIndex(item => item.kind === 'hosted');
  if (hostedAt >= 0) {
    next.splice(hostedAt, 0, stop);
  } else {
    next.push(stop);
  }
  routeStops = next;
 }
 function addHostedStop() {
  error = '';
  const run = hostedLabel.trim();
  if (!run) {
    error = 'Informe a etiqueta hospedada.';
    return;
  }
  for (const stop of routeStops) {
    if (stop.kind === 'hosted' && stop.run === run) {
      error = 'Essa etiqueta já está na ordem.';
      return;
    }
  }
  routeStops = routeStops.concat([{kind: 'hosted', run}]);
 }
 function canMoveStop(index: number, delta: number) {
  const target = index + delta;
  const moving = routeStops[index];
  const displaced = routeStops[target];
  return Boolean(moving && displaced && moving.kind === displaced.kind);
 }
 function moveStop(index: number, delta: number) {
  if (!canMoveStop(index, delta)) {
    error = 'As máquinas ficam antes dos planos hospedados.';
    return;
  }
  const moving = routeStops[index];
  if (!moving) {
    return;
  }
  error = '';
  const next = routeStops.slice();
  next.splice(index, 1);
  next.splice(index + delta, 0, moving);
  routeStops = next;
 }
 function toggleHosted(index: number) {
  const stop = routeStops[index];
  if (!stop || stop.kind !== 'hosted') {
    return;
  }
  const next = routeStops.slice();
  next[index] = {kind: 'hosted', run: stop.run, enabled: stop.enabled === false};
  routeStops = next;
 }
 async function connectGitHub() {
  await run(async () => {
    const started = await api('/github/manifest/start', 'POST', {});
    const posted = document.createElement('form');
    posted.method = 'POST';
    posted.action = 'https://github.com/settings/apps/new?state=' + encodeURIComponent(String(started.state || ''));
    const input = document.createElement('input');
    input.type = 'hidden';
    input.name = 'manifest';
    input.value = JSON.stringify(started.manifest);
    posted.append(input);
    document.body.append(posted);
    posted.submit();
  });
 }
 async function saveGiteaInstance() {
  await run(async () => {
    await api('/gitea', 'PUT', {instance: settings.gitea_instance});
    await reload();
    success = 'Instância Gitea salva.';
  });
 }
 async function registerGitea() {
  const labels = giteaLabels.split(',').map(item => item.trim()).filter(Boolean);
  await run(async () => {
    await api('/gitea/runners', 'POST', {machine: giteaMachine, name: giteaName, labels, version: giteaVersion, sha256_amd64: giteaShaAmd64, sha256_arm64: giteaShaArm64, token: giteaToken});
    giteaToken = '';
    await reload();
    success = 'Inscrição enviada para a máquina. O token não fica no painel.';
  });
 }
 function dialogTitle(kind: string) {
  const titles: Record<string, string> = {pool: 'Configurar conjunto', machine: 'Configurar máquina', ssh: 'Instalação por SSH privado', enrollment: 'Cadastrar máquina', migration: 'Revisar migração', group: 'Grupo de runners', logs: 'Registros', 'agent-command': 'Remover o agente'};
  return titles[kind] || 'Painel';
 }
 function holdMachine(id: string, mode: 'paused' | 'draining') {
  const draining = mode === 'draining';
  ask(draining
    ? 'Drenar esta máquina? Ela espera o trabalho em andamento e não aceita outro. O registro no GitHub e o serviço continuam.'
    : 'Pausar esta máquina? Ela deixa de receber trabalhos novos. O registro no GitHub e o serviço continuam. Um trabalho já aceito termina.',
  async () => {
    await api('/machines/' + id + '/' + (draining ? 'drain' : 'pause'), 'POST', {});
    await reload();
    success = draining ? 'Máquina drenando. O registro continua.' : 'Máquina pausada. O registro continua.';
  });
 }
 function resumeMachine(id: string) {
  ask('Voltar a receber trabalho nesta máquina?', async () => {
    await api('/machines/' + id + '/resume', 'POST', {});
    await reload();
    success = 'Máquina no ar de novo.';
  });
 }
 function removeRegistration(id: string) {
  ask('Remover o registro do runner? Só segue sem trabalho em andamento. O GitHub apaga o registro e o serviço local sai. A identidade, os registros e /var/lib/fleet-runner ficam.', async () => {
    await api('/machines/' + id + '/remove', 'POST', {});
    await reload();
    success = 'Remoção do registro pedida.';
  });
 }
 function showUninstall(id: string) {
  ask('Mostrar o comando para remover o agente? O registro do runner precisa já ter saído. Identidade, registros e /var/lib/fleet-runner ficam.', async () => {
    const result = await api('/machines/' + id + '/uninstall-agent', 'POST', {});
    agentCommand = String(result.command || '');
    form = 'agent-command';
  });
 }
 function togglePool(pool: Row) {
  const enable = !pool.enabled;
  const apply = async () => {
    await api('/pools/' + pool.id, 'PUT', {...pool, enabled: enable});
    await reload();
    success = enable ? 'Conjunto ativo.' : 'Conjunto pausado. Os registros no GitHub continuam.';
  };
  if (enable) {
    void run(apply);
    return;
  }
  ask('Pausar este conjunto? Ele deixa de enviar trabalhos novos. Os runners já registrados no GitHub continuam.', apply);
 }
 async function copyAgentCommand() {
  if (!agentCommand) {
    return;
  }
  try {
    await navigator.clipboard.writeText(agentCommand);
    success = 'Comando copiado.';
  } catch (caught) {
    error = caught instanceof Error ? caught.message : 'Não consegui copiar. Selecione o comando e copie manualmente.';
  }
 }
 function removeStop(index: number) {
  const next: RouteStop[] = [];
  for (let at = 0; at < routeStops.length; at += 1) {
    if (at !== index) {
      const stop = routeStops[at];
      if (stop) {
        next.push(stop);
      }
    }
  }
  routeStops = next;
 }
 function loadSelectedRoute() {
  const found = rows('route').find(item => item.id === selectedRoute);
  if (!found) {
    routeName = 'Ordem principal';
    routeStops = [];
    return;
  }
  routeName = typeof found.name === 'string' && found.name ? found.name : 'Ordem principal';
  routeStops = asStops(found.stops);
 }
 async function saveRoute() {
  await run(async () => {
    const payload = {name: routeName, stops: routeStops};
    if (selectedRoute) {
      await api('/routes/' + selectedRoute, 'PUT', payload);
    } else {
      const created = await api('/routes', 'POST', payload);
      selectedRoute = String(created.id || '');
    }
    await reload();
    success = 'Ordem salva. O próximo trabalho usa esta ordem.';
  });
 }
 async function deleteRoute() {
  if (!selectedRoute) {
    return;
  }
  await api('/routes/' + selectedRoute, 'DELETE');
  selectedRoute = '';
  routeName = 'Ordem principal';
  routeStops = [];
  await reload();
  success = 'Ordem removida.';
 }
  async function previewPasted() {
  error = '';
  if (!selectedRoute) {
    error = 'Salve ou selecione uma ordem antes de ajustar o fluxo.';
    return;
  }
  if (!pastedWorkflow.trim()) {
    error = 'Cole o fluxo.';
    return;
  }
  await run(async () => {
    try {
      const result = await api('/workflows/preview', 'POST', {content: pastedWorkflow, job: pastedJob, route: selectedRoute});
      pastedJobs = Array.isArray(result.jobs) ? result.jobs : [];
      pastedAfter = typeof result.after === 'string' ? result.after : '';
      if (typeof result.job === 'string') {
        pastedJob = result.job;
      }
      if (!pastedAfter) {
        success = 'Este fluxo tem mais de um trabalho. Escolha qual ajustar.';
      }
    } catch (caught) {
      const message = caught instanceof Error ? caught.message : String(caught);
      if (message.includes('complex destination')) {
        throw new Error('Esse trabalho não entra neste ajuste: matriz, needs, grupo ou fluxo reutilizável.');
      }
      throw caught;
    }
  });
 }
 function enrollmentCommand(server: string) {
  return "f=$(mktemp /tmp/runner-fleet-install.XXXXXX) && curl -fsS --proto '=https' '" + server + "/downloads/install.sh' -o \"\$f\" || { echo 'Não consegui gravar o instalador em /tmp. A linha do curl acima diz se foi rede, disco cheio ou permissão.' >&2; false; } && env RF_SERVER='" + server + "' sh \"\$f\" && rm -f \"\$f\"";
 }
 async function copyCode() {
  if (!enrollment?.code) {
    return;
  }
  try {
    await navigator.clipboard.writeText(String(enrollment.code));
    success = 'Código copiado.';
  } catch (caught) {
    error = caught instanceof Error ? caught.message : 'Não consegui copiar o código.';
  }
 }
 async function copyEnrollment() {
  if (!enrollment) {
    return;
  }
  try {
    await navigator.clipboard.writeText(enrollmentCommand(String(enrollment.server || '')));
    success = 'Comando copiado.';
  } catch (caught) {
    error = caught instanceof Error ? caught.message : 'Não consegui copiar. Selecione o comando e copie manualmente.';
  }
 }
 async function copyPasted() {
  if (!pastedAfter) {
    return;
  }
  try {
    await navigator.clipboard.writeText(pastedAfter);
    success = 'YAML ajustado copiado.';
  } catch (caught) {
    error = caught instanceof Error ? caught.message : 'Não consegui copiar. Selecione o YAML e copie manualmente.';
  }
 }
 async function configureBackup(){await run(async()=>{await api('/backups/config','PUT',{enabled:true,endpoint:backupEndpoint,region:'auto',bucket:backupBucket,prefix:'backups',access_key:backupAccess,secret_key:backupSecret,password:backupPassword,retention_days:backupRetention,interval_hours:backupInterval});backupPassword='';backupAccess='';backupSecret='';success='Cópia configurada. Guarde a senha e o kit de recuperação.'})}
 async function showLogs(j:Row){await run(async()=>{const r=await fetch('/api/jobs/'+j.id+'/logs');logs=await r.text();if(!r.ok)throw Error(logs);form='logs'})}
 function focusDialog(node: HTMLElement) {
  node.focus();
 }
 function portal(node: HTMLElement) {
  document.body.appendChild(node);
  return {
    destroy() {
      node.remove();
    }
  };
 }
 function closeForm() {
  form = '';
  enrollment = null;
  sshKey = '';
  rootPassword = '';
  logs = '';
 }
 function onKey(event: KeyboardEvent) {
  if (event.key !== 'Escape') {
    return;
  }
  if (confirmText) {
    confirmText = '';
    confirmRun = null;
    error = '';
    return;
  }
  if (elevation) {
    elevation = false;
    afterElevation = null;
    elevatedPassword = '';
    elevatedOTP = '';
    error = '';
    return;
  }
  if (form) {
    closeForm();
  }
 }
</script>
<svelte:head><title>{known?(pages.find((item)=>item.key===tab)?.label||'Runner Fleet')+' · Runner Fleet':'Página não encontrada · Runner Fleet'}</title><meta name="description" content="Painel para instalar runners Linux e escolher onde cada trabalho do GitHub Actions roda."/></svelte:head>
<svelte:window onkeydown={onKey}/>
{#if loadError}
<main class="gate">
  <section class="gate-form">
    <section class="card gate-card">
      <h1>Não consegui carregar o painel</h1>
      <p>{loadError}</p>
      <button type="button" class="primary" onclick={() => location.reload()}>Recarregar</button>
    </section>
  </section>
</main>
{:else if !auth.authenticated}
<main class="gate">
  <section class="gate-brand">
    <p class="wordmark">Runner Fleet</p>
    <p>Instale runners Linux e escolha onde cada trabalho do GitHub Actions roda.</p>
  </section>
  <section class="gate-form">
  <section class="card gate-card">
    <h1>{loginMode==='recover'?'Recuperar acesso':auth.setup_required?'Criar administrador':'Entrar'}</h1>
    <p class="muted">{auth.setup_required?'Use o código emitido no servidor. A senha precisa ter 12 caracteres ou mais.':loginMode==='recover'?'Defina uma senha nova com o código de uso único.':'Use o e-mail e a senha do administrador.'}</p>
    <form onsubmit={e=>{e.preventDefault();login()}}>
      {#if auth.setup_required||loginMode==='recover'}<label class="field">Código de uso único<input bind:value={code} autocomplete="off" required/></label>{/if}
      {#if loginMode!=='recover'}<label class="field">E-mail<input type="email" bind:value={email} autocomplete="username" required/></label>{/if}
      <label class="field">Senha<input type="password" bind:value={password} minlength={auth.setup_required||loginMode==='recover'?12:1} autocomplete="current-password" required/></label>
      {#if !auth.setup_required&&loginMode!=='recover'}
        {#if showOTP}<label class="field">Código do autenticador<input bind:value={otp} autocomplete="one-time-code"/></label>
        {:else}<button type="button" class="text" onclick={()=>showOTP=true}>Tenho autenticador</button>{/if}
      {/if}
      <button class="primary" disabled={busy}>{busy?'Aguarde…':loginMode==='recover'?'Redefinir senha':auth.setup_required?'Criar administrador':'Entrar'}</button>
    </form>
    <button type="button" class="text" onclick={()=>{loginMode=loginMode==='recover'?'':'recover';showOTP=false}}>{loginMode==='recover'?'Voltar à entrada':'Tenho um código de recuperação'}</button>
  </section>
  </section>
</main>
{:else}
<div class="shell">
  <aside>
    <p class="wordmark">Runner Fleet</p>
    <nav aria-label="Páginas">
      {#each pages as item}
        <a href={item.href} aria-current={tab===item.key?'page':undefined}>
          {item.label}
          {#if item.key==='alerts'&&openAlerts}<span class="count">{openAlerts}</span>{/if}
        </a>
      {/each}
    </nav>
    <p class="live"><span class="dot" class:connected={live}></span>{live?'Atualização ao vivo':'Reconectando'}</p>
  </aside>
  <div class="stage">
    <div class="progress" class:on={busy} role="progressbar" aria-hidden={busy?undefined:true} aria-label="Aguarde"></div>
    {#if known}
    <header>
      <div>
        <h1>{pages.find((item)=>item.key===tab)?.label}</h1>
        <p class="muted">{intro[tab]}</p>
      </div>
      <div class="header-actions">
        {#if tab==='machines'||(tab==='overview'&&hasMachine)}<button type="button" class="primary" onclick={newCode}>Instalar runner</button>{/if}
        {#if tab==='pools'}<button type="button" class="primary" onclick={()=>openForm('pool')}>Criar conjunto</button>{/if}
        <button type="button" onclick={()=>run(async()=>{await api('/auth/logout','POST',{});location.reload()})}>Sair</button>
      </div>
    </header>

    {#if tab==='overview'}
      {#if noMachine}
        <section class="callout"><h2>Instale o runner</h2><p>Um comando, na máquina que vai executar o trabalho. Ela não precisa deste repositório.</p><button type="button" class="primary" onclick={newCode}>Instalar runner</button></section>
      {:else if noOnline}
        <section class="callout"><h2>Nenhuma máquina no ar</h2><p>{offlineSummary}. O cadastro existe. Sem contato, ela não recebe trabalho.</p><a class="button primary" href="/maquinas">Ver máquinas</a></section>
      {:else if !settings.github_configured}
        <section class="callout"><h2>Conecte o GitHub</h2><p>Autorize a App. A chave fica no servidor e não aparece aqui.</p><button type="button" class="primary" disabled={busy} onclick={connectGitHub}>Conectar com o GitHub</button></section>
      {:else if noRoute}
        <section class="callout"><h2>Defina a ordem</h2><p>Suas máquinas primeiro. Depois, as etiquetas hospedadas, na ordem que você escolher.</p><a class="button primary" href="/migracao">Definir ordem</a></section>
      {:else}
        <section class="callout"><h2>A ordem está salva</h2><p>O próximo trabalho usa a primeira parada disponível: máquina no ar, ou a próxima etiqueta hospedada ligada.</p><a class="button" href="/migracao">Rever ordem</a></section>
      {/if}
      <dl class="meters">
        <div><dt>No ar</dt><dd>{onlineMachines}<span> / {machineCount}</span></dd></div>
        <div><dt>Reservas ativas</dt><dd>{activeReservations}</dd></div>
        <div><dt>Trabalhos na fila</dt><dd>{queuedJobs}</dd></div>
        <div><dt>Repositórios</dt><dd>{repositoryCount}</dd></div>
      </dl>
      <div class="split">
        <section class="card">
          <h2>Saúde da frota</h2>
          {#if noMachine}<p class="muted">Nenhuma máquina ainda.</p>{/if}
          {#each allMachine as m (m.id)}
            <div class="line">
              <div><b>{m.name}</b><small>{m.arch} · {stamp(m.last_seen)}</small></div>
              <span class="badge" class:good={m.state==='online'} class:bad={m.state==='offline'||m.state==='revoked'} class:warn={m.state==='draining'||m.state==='paused'||m.state==='removing'}>{labelOf(m.state)}</span>
            </div>
          {/each}
        </section>
        <section class="card">
          <h2>Consumo observado</h2>
          <dl class="meters compact">
            <div><dt>Minutos hospedados</dt><dd>{state.analytics?.hosted_minutes||0}</dd></div>
            <div><dt>Minutos próprios</dt><dd>{state.analytics?.self_hosted_minutes||0}</dd></div>
            <div><dt>Pico simultâneo</dt><dd>{state.analytics?.peak_concurrency||0}</dd></div>
          </dl>
          {#if state.analytics?.hosted_minutes||state.analytics?.self_hosted_minutes}<p class="muted">Estimativa hospedada: {state.analytics?.estimated_hosted_cost||0}. O preço se ajusta em Configurações.</p>{/if}
        </section>
      </div>

    {:else if tab==='repositories'}
      <section class="card">
        <div class="toolbar"><h2>Conexões GitHub</h2><button type="button" disabled={busy} onclick={()=>action('/github/refresh',{})}>Atualizar instalações</button></div>
        <p class="muted">Acesso limitado aos repositórios selecionados na GitHub App. Nenhum fluxo é modificado no inventário.</p>
        <div class="toolbar align-end">
          <label class="field grow">Instalação
            <select bind:value={selectedInstallation}><option value={0}>Selecione a instalação</option>{#each allInstallation as i}<option value={i.id}>{i.owner} · #{i.id}{i.active===false?' (revogada)':''}</option>{/each}</select>
          </label>
          <button type="button" class="primary" disabled={busy||!selectedInstallation} onclick={scan}>Executar inventário</button>
          <button type="button" disabled={!selectedInstallation} onclick={()=>{groupOrganization=rows('installation').find(i=>i.id===Number(selectedInstallation))?.owner||'';form='group'}}>Criar grupo restrito</button>
        </div>
        {#each allScan as scan}
          <div class="notice">
            <b>#{scan.installation} · {labelOf(scan.state)}</b>
            <span>{scan.repositories||0} repositórios · {scan.jobs||0} trabalhos · {stamp(scan.finished)}</span>
            {#if scan.errors?.length}<details><summary>{scan.errors.length} lacunas de cobertura</summary>{#each scan.errors as msg}<p>{msg}</p>{/each}</details>{/if}
          </div>
        {/each}
      </section>
      <section class="card">
        <h2>Executores e grupos</h2>
        {#each allRunner as r}<div class="line"><div><b>{r.target}</b><small>{r.scope==='org'?'Organização':'Repositório'} · {namesOf(r,'runners').join(', ') || 'nenhum runner'}</small></div></div>{/each}
        {#each allGroup as g}<div class="line"><div><b>{g.target}</b><small>{namesOf(g,'runner_groups').join(', ') || 'Nenhum grupo listado.'}</small></div></div>{/each}
        {#if noRunner}<p class="muted">Nenhum runner ou grupo visto neste inventário.</p>{/if}
      </section>
      <div class="toolbar"><h2>Repositórios</h2><input class="search" placeholder="Filtrar repositórios…" bind:value={search}/></div>
      <section class="card table-wrap">
        <table>
          <thead><tr><th>Repositório</th><th>Visibilidade</th><th>Ramo</th><th>Observado</th></tr></thead>
          <tbody>{#each viewRepository as r}<tr><td><a href={r.html_url} target="_blank" rel="noreferrer">{r.full_name}</a></td><td>{r.private?'Privado':'Público'}</td><td>{r.default_branch}</td><td>{stamp(r.observed_at)}</td></tr>{/each}</tbody>
        </table>
        {#if noRepository}<p class="empty">Execute o inventário após conectar a App.</p>{/if}
      </section>

    {:else if tab==='workflows'}
      <section class="card">
        <div class="toolbar"><h2>Ordem de destino</h2><a class="button" href="/maquinas">Cadastrar máquina</a></div>
        <p class="muted">As máquinas vêm primeiro. Em seguida, uma ou mais etiquetas hospedadas, na ordem: por exemplo boat, instabox-medium e ubuntu-latest. Uma máquina entra se estiver no ar, vista há no máximo 45 segundos e sem interrupção. Etiqueta desligada é pulada no próximo trabalho. Isso não troca o destino depois que o trabalho já foi enviado, e o Fleet não chama a API desses planos.</p>
        <label class="field">Nome da ordem<input bind:value={routeName}/></label>
        {#if !noRoute}
          <label class="field">Ordem salva<select bind:value={selectedRoute} onchange={loadSelectedRoute}><option value="">Nova</option>{#each allRoute as route}<option value={route.id}>{route.name}</option>{/each}</select></label>
        {/if}
        {#each routeStops as stop, index}
          <div class="line">
            <div><b>{stop.kind==='machine'?routeMachineName(stop.machine):stop.run}</b><small>{stop.kind==='machine'?stop.labels.join(', '):(stop.enabled===false?'Desligada':'Ligada')}</small></div>
            <div class="actions">
              {#if stop.kind==='hosted'}<button type="button" onclick={()=>toggleHosted(index)}>{stop.enabled===false?'Ligar':'Desligar'}</button>{/if}
              <button type="button" disabled={!canMoveStop(index,-1)} onclick={()=>moveStop(index,-1)}>Subir</button>
              <button type="button" disabled={!canMoveStop(index,1)} onclick={()=>moveStop(index,1)}>Descer</button>
              <button type="button" onclick={()=>removeStop(index)}>Remover</button>
            </div>
          </div>
        {/each}
        {#if !routeStops.length}<p class="muted">Nenhuma parada ainda. Coloque as máquinas e, no fim, uma ou mais etiquetas hospedadas.</p>{/if}
        <div class="split tight">
          <label class="field">Máquina<select bind:value={routeMachine}><option value="">Escolha</option>{#each allMachine as m}<option value={m.id}>{m.name}</option>{/each}</select></label>
          <label class="field">Etiqueta hospedada<input bind:value={hostedLabel} placeholder="boat, instabox-medium ou ubuntu-latest" spellcheck="false"/></label>
        </div>
        <div class="actions wrap">
          <button type="button" onclick={addMachineStop}>Adicionar máquina</button>
          <button type="button" onclick={addHostedStop}>Adicionar plano hospedado</button>
          <button type="button" class="primary" disabled={busy} onclick={saveRoute}>Salvar ordem</button>
          {#if selectedRoute}<button type="button" class="danger" disabled={busy} onclick={()=>ask('Apagar esta ordem? Trabalhos que já apontam para ela deixam de consultar o Fleet.', deleteRoute)}>Apagar ordem</button>{/if}
        </div>
        <p>No trabalho, a linha fica:</p>
        <pre>{routeLine}</pre>
        <p class="muted">O pedido de alteração insere o trabalho <code>fleet</code> antes do trabalho escolhido. Sem uma ordem selecionada, o botão abaixo continua a troca permanente de etiquetas.</p>
      </section>
      <section class="card">
        <h2>Colar fluxo</h2>
        <p class="muted">Cole o YAML aqui para ver o arquivo já ajustado com a ordem salva. Nada é gravado e o GitHub não é chamado.</p>
        <label class="field">Fluxo<textarea rows="12" bind:value={pastedWorkflow} spellcheck="false"></textarea></label>
        {#if pastedJobs.length>1}<label class="field">Trabalho<select bind:value={pastedJob}><option value="">Escolha</option>{#each pastedJobs as job}<option value={job.id}>{job.id} · {job.reason}</option>{/each}</select></label>{/if}
        <div class="actions wrap">
          <button type="button" class="primary" disabled={busy} onclick={previewPasted}>Mostrar YAML ajustado</button>
          {#if pastedAfter}<button type="button" disabled={busy} onclick={copyPasted}>Copiar</button>{/if}
        </div>
        {#if pastedAfter}<pre>{pastedAfter}</pre>{/if}
      </section>
      <div class="toolbar"><p class="muted">Diagnóstico baseado em arquivos e execuções observadas. Selecione uma ordem salva para o pedido de alteração consultar o Fleet na hora do trabalho.</p><input class="search" placeholder="Filtrar fluxo ou repositório…" bind:value={search}/></div>
      <details class="fold"><summary>Troca permanente de etiquetas</summary><div class="fold-body"><p class="muted">Isto substitui a linha <code>runs-on</code> de forma fixa. A ordem acima não usa este campo.</p><label class="field">Etiquetas<input bind:value={migrationLabels} spellcheck="false"/></label></div></details>
      {#each viewWorkflow as w}
        <section class="card">
          <div class="toolbar"><h2>{w.repository}</h2><span class="badge">{w.ref}</span></div>
          <p class="muted">{w.path} · SHA {w.sha?.slice(0,10)}</p>
          {#each w.jobs||[] as j}
            <div class="line">
              <div>
                <b>{j.id}</b>
                <small>{j.labels?.join(' + ')||j.reusable||'Destino não resolvido'}</small>
                <small>{j.reason}</small>
                {#if migrationBlock(j)}<small>{migrationBlock(j)}</small>{/if}
              </div>
              <div class="actions">
                <span class="badge">{labelOf(j.status)}</span>
                <button type="button" disabled={busy||migrationBlock(j)!==''} onclick={()=>previewMigration(w,j)}>Revisar alteração</button>
              </div>
            </div>
          {/each}
        </section>
      {/each}
      {#if noWorkflow}<p class="empty">Nenhum fluxo analisado ainda. Expressões não resolvidas são identificadas e não são substituídas automaticamente.</p>{/if}

    {:else if tab==='machines'}
      <section class="card">
        <h2>Instalar um runner</h2>
        <p class="muted">A máquina não precisa deste repositório. Copie o código e um comando. O instalador pede o código no terminal. O mesmo comando vale no Debian, Ubuntu, Rocky, AlmaLinux, Fedora, Amazon Linux e SUSE.</p>
        <p class="muted">Pausar e drenar param trabalhos novos e deixam o registro no GitHub. Remover registro apaga o runner depois que o trabalho termina. Remover agente é um segundo comando, nesta máquina, e não apaga identidade, registros nem /var/lib/fleet-runner. Um runner chamado direto pela etiqueta do GitHub continua visível lá até a remoção.</p>
        <button type="button" class="text" onclick={()=>form='ssh'}>Instalar por SSH quando o painel alcança a máquina</button>
      </section>
      <div class="toolbar"><input class="search" placeholder="Filtrar máquinas…" bind:value={search}/></div>
      <div class="cards">
        {#each viewMachine as m (m.id)}
          <section class="card">
            <div class="toolbar"><h2>{m.name}</h2><span class="badge" class:good={m.state==='online'} class:bad={m.state==='offline'||m.state==='revoked'} class:warn={m.state==='draining'||m.state==='paused'||m.state==='removing'}>{labelOf(m.state)}</span></div>
            <p class="muted">{archLabel(m.arch)}{m.shared?' · compartilhada com outros serviços':''}</p>
            <dl class="meters compact">
              <div><dt>Vagas</dt><dd>{m.max_slots}</dd></div>
              <div><dt>CPU</dt><dd>{m.cpu}</dd></div>
              <div><dt>Memória</dt><dd>{m.memory_mb} MB</dd></div>
            </dl>
            <p class="muted">Último contato: {stamp(m.last_seen)}</p>
            {#if m.state==='revoked'}
              <p class="error">Revogada. Essa identidade não volta ao canal. Verificar não roda.</p>
            {:else if !m.last_seen}
              <p class="error">Cadastrou e ainda não conectou. Verificar não roda sem esse contato.</p>
            {:else}
              <p class:success={m.doctor?.ready||m.doctor?.service_ready} class:error={m.doctor&&!m.doctor.ready&&!m.doctor.service_ready}>{m.doctor?.ready?'Docker sem root pronto. ':''}{m.doctor?.service_ready?'Runner persistente pronto.':''}{!m.doctor?.ready&&!m.doctor?.service_ready?(explain(m.doctor?.error||'Ainda não verificado.')):''}</p>
            {/if}
            {#if m.telemetry?.cpu_count}<p class="muted">CPU {m.telemetry.cpu_count} · memória livre {m.telemetry.memory_available_mb} MB · disco livre {m.telemetry.disk_available_mb} MB</p>{/if}
            <div class="actions wrap">
              <button type="button" onclick={()=>openForm('machine',m)}>Configurar</button>
              <button type="button" onclick={()=>action('/machines/'+m.id+'/doctor',{})}>Verificar</button>
              {#if m.state==='paused'||m.state==='draining'}
                <button type="button" onclick={()=>resumeMachine(String(m.id))}>Retomar</button>
              {:else if !['removing','revoked','terminated','terminating'].includes(String(m.state))}
                <button type="button" onclick={()=>holdMachine(String(m.id),'paused')}>Pausar</button>
                <button type="button" onclick={()=>holdMachine(String(m.id),'draining')}>Drenar</button>
              {/if}
              {#if m.state!=='removing'}<button type="button" class="danger" onclick={()=>removeRegistration(String(m.id))}>Remover registro</button>{/if}
              <button type="button" onclick={()=>showUninstall(String(m.id))}>Remover agente</button>
              <button type="button" onclick={()=>{updateFor=m.id;updateURL=''}}>Atualizar o agente</button>
              <button type="button" class="danger" onclick={()=>ask('Revogar esta máquina? Ela deixa de receber trabalho. O registro no GitHub não sai por aqui.', async()=>{await api('/machines/'+m.id+'/revoke','POST',{});await reload();success='Máquina revogada.'})}>Revogar</button>
            </div>
            {#if updateFor===m.id}
              <p class="muted">Isto troca o programa do agente. Vagas, CPU e memória ficam em Configurar.</p>
              <label class="field">Endereço HTTPS da versão publicada<input bind:value={updateURL} placeholder="https://"/></label>
              <div class="actions">
                <button type="button" disabled={busy||!updateURL.startsWith('https://')} onclick={()=>action('/machines/'+m.id+'/update',{url:updateURL})}>Enviar atualização</button>
                <button type="button" onclick={()=>{updateFor='';updateURL=''}}>Cancelar</button>
              </div>
            {/if}
          </section>
        {/each}
      </div>
      {#if noMachine}<p class="empty">Nenhuma máquina ainda. Use Instalar runner. A máquina não precisa deste repositório.</p>{/if}

    {:else if tab==='pools'}
      <p class="lead">O conjunto diz quais máquinas podem receber o trabalho desse repositório.</p>
      <div class="cards">
        {#each allPool as p (p.id)}
          <section class="card">
            <div class="toolbar"><h2>{p.name}</h2><span class="badge" class:good={p.enabled} class:warn={!p.enabled}>{p.enabled?'Ativo':'Pausado'}</span></div>
            <p>{p.target} <span class="muted">· {labelOf(p.scope)}</span></p>
            <div class="chips">{#each p.labels as l}<span class="badge">{l}</span>{/each}</div>
            <dl class="meters compact">
              <div><dt>Vagas</dt><dd>{activeByPool[String(p.id)] || 0}<span> / {p.max}</span></dd></div>
              <div><dt>CPU por trabalho</dt><dd>{p.cpu}</dd></div>
              <div><dt>Memória por trabalho</dt><dd>{p.memory_mb} MB</dd></div>
            </dl>
            <p class="muted">{archLabel(p.arch)}{p.weight&&p.weight!==1?' · peso '+p.weight:''} · {p.execution==='service'?'serviço persistente':'container temporário'} · {p.machines?.length||0} máquinas{p.spot?' · EC2 Spot ou sob demanda, se quiser':''}</p>
            <p class="muted">Pausar deixa de enviar trabalhos novos e não apaga os registros. Capacidade ociosa acima do mínimo ainda sai no GitHub.</p>
            {#if p.spot}
              <p class="muted">{spotCount[String(p.id)] || 0} máquinas na nuvem registradas</p>
              {#each spotPreview as launch (launch.id)}{#if launch.pool===p.id}<small>EC2 {launch.instance_type} · {labelOf(launch.market)} · {labelOf(launch.state)}{launch.error_code?' · '+launch.error_code:''}</small>{/if}{/each}
            {/if}
            <div class="actions wrap">
              <button type="button" onclick={()=>openForm('pool',p)}>Editar</button>
              <button type="button" onclick={()=>togglePool(p)}>{p.enabled?'Pausar':'Ativar'}</button>
              <button type="button" class="danger" onclick={()=>ask('Excluir este conjunto? Ele não pode ter instância ativa.', async()=>{await api('/pools/'+p.id,'DELETE');await reload();success='Conjunto excluído.'})}>Excluir</button>
            </div>
          </section>
        {/each}
      </div>
      {#if noPool}<p class="empty">Nenhum conjunto. Instale uma máquina e escolha o repositório.</p>{/if}
      <section class="card">
        <h2>Instâncias e reservas</h2>
        {#each viewInstance as v}
          <div class="line">
            <div><b>{v.name}</b><small>{v.pool} · {labelOf(v.state)}{v.error?' · '+v.error:''}</small></div>
            <div class="actions">
              <button type="button" onclick={()=>{logs=rows('agentlog').find(l=>l.id===v.id)?.log||'Nenhum registro do runner recebido.';form='logs'}}>Diagnóstico</button>
              {#if !['removed','failed'].includes(v.state)}<button type="button" onclick={()=>ask('Remover este runner? O registro no GitHub é apagado quando ele estiver livre, e o serviço local sai. Um trabalho em andamento não é cancelado.', async()=>{await api('/instances/'+v.id+'/drain','POST',{});await reload();success='Remoção deste runner pedida.'})}>Remover este runner</button>{/if}
            </div>
          </div>
        {/each}
        {#if noInstance}<p class="muted">Nenhuma reserva no momento.</p>{/if}
      </section>

    {:else if tab==='jobs'}
      <div class="toolbar"><p class="muted">Execuções vistas no GitHub.</p><input class="search" placeholder="Filtrar execuções…" bind:value={search}/></div>
      <section class="card table-wrap">
        <table>
          <thead><tr><th>Trabalho / repositório</th><th>Estado</th><th>Runner observado</th><th>Duração</th><th></th></tr></thead>
          <tbody>
            {#each viewJob as j}
              <tr>
                <td><b>{j.name}</b><small>{j.repository}</small><small>{j.labels?.join(', ')}</small>{#if j.queue_reason}<small class="warning">{j.queue_reason}</small>{/if}</td>
                <td><span class="badge" class:good={j.conclusion==='success'} class:bad={j.conclusion==='failure'||j.conclusion==='failed'}>{labelOf(j.conclusion||j.status)}</span></td>
                <td>{j.runner_name||'Ainda não atribuído'}</td>
                <td>{duration(j)}</td>
                <td><button type="button" onclick={()=>showLogs(j)}>Registros</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
        {#if noJob}<p class="empty">Sem execuções observadas no período.</p>{/if}
      </section>

    {:else if tab==='alerts'}
      {#each allAlert as a}
        <section class="card">
          <div class="toolbar"><h2>{a.title}</h2><span class="badge" class:bad={!a.acknowledged}>{a.acknowledged?'Reconhecido':'Aberto'}</span></div>
          <p>{a.message}</p>
          <small>{stamp(a.created)}</small>
          {#if !a.acknowledged}<button type="button" onclick={()=>action('/alerts/'+encodeURIComponent(a.id)+'/ack',{})}>Reconhecer</button>{/if}
        </section>
      {/each}
      {#if noAlert}<p class="empty">Nenhum alerta registrado.</p>{/if}

    {:else if tab==='audit'}
      <div class="audit-list">
        {#each audit as a}
          {@const outcome = auditOutcome(String(a.result || ''))}
          <article class="audit-item" class:good={outcome.tone==='good'} class:bad={outcome.tone==='bad'} class:warn={outcome.tone==='warn'}>
            <div class="audit-main">
              <h2>{auditTitle(a)}</h2>
              <p class="when">{stamp(a.created)}</p>
            </div>
            <span class="badge" class:good={outcome.tone==='good'} class:bad={outcome.tone==='bad'} class:warn={outcome.tone==='warn'}>{outcome.label}</span>
            <dl class="facts">
              <div><dt>Quem</dt><dd>{auditWho(String(a.actor || ''))}</dd></div>
              <div><dt>Onde</dt><dd>{auditWhere(a)}</dd></div>
              <div><dt>Como</dt><dd>{auditHow(a)}</dd></div>
            </dl>
            {#if outcome.note}<p class="audit-note">{outcome.note}</p>{/if}
          </article>
        {/each}
      </div>
      {#if !audit.length}<p class="empty">Nenhum evento ainda.</p>{/if}

    {:else if tab==='settings'}
      <div class="split">
        <section class="card">
          <h2>GitHub</h2>
          {#if settings.github_configured}
            <p class="muted">App {settings.github_app_id||'—'}{settings.github_slug?' · '+settings.github_slug:''}. A chave privada não volta para o navegador.</p>
            {#if settings.github_install_url}<p><a href={settings.github_install_url} target="_blank" rel="noreferrer">Instalar nas contas</a></p>{/if}
            {#if !noInstallation}
              {#each allInstallation as installed}
                <div class="line"><div><b>{installed.owner}</b><small>{installed.scope_type==='Organization'?'Organização':'Conta'}{installed.active===false?' · revogada':''}</small></div></div>
              {/each}
            {:else}
              <p class="muted">Nenhuma instalação vista ainda. Instale a App e atualize em Repositórios.</p>
            {/if}
          {:else}
            <p class="muted">Autorize no GitHub. A chave fica no servidor e não aparece aqui.</p>
          {/if}
          <button type="button" class="primary" disabled={busy} onclick={connectGitHub}>Conectar com o GitHub</button>
          <details class="fold">
            <summary>Já tenho uma App</summary>
            <div class="fold-body">
              <ol>
                <li>Crie uma GitHub App nas configurações de desenvolvedor do GitHub. A página inicial aponta para o painel, e os eventos usam o endereço abaixo.</li>
                <li>Eventos: <code>workflow_job</code>, <code>installation</code> e <code>installation_repositories</code>. Leitura: Metadata, Contents e Actions. Escrita: Administration, Workflows, Pull requests e os runners da organização.</li>
                <li>Cole o identificador da App, a chave privada e o segredo dos eventos. A chave não volta para esta tela.</li>
                <li>Instale a App nas contas desejadas e vá a Repositórios, Atualizar instalações, Executar inventário.</li>
              </ol>
              <p class="warning">Conceda somente as permissões que pretende usar. A App cria e consulta runners. Ela não garante que o GitHub atribua um trabalho elegível à sua máquina.</p>
              <form onsubmit={e=>{e.preventDefault();run(async()=>{await api('/github/app','PUT',{app_id:appID,private_key:appKey,webhook_secret:webhookSecret});appKey='';webhookSecret='';await reload();success='App configurada.'})}}>
                <label class="field">Identificador da App<input bind:value={appID} required/></label>
                <label class="field">Chave privada PEM<textarea bind:value={appKey} rows="5" autocomplete="off" spellcheck="false" required></textarea></label>
                <label class="field">Segredo dos eventos<input type="password" bind:value={webhookSecret} minlength="24" required/></label>
                <p class="muted">Endereço dos eventos: {typeof location!=='undefined'?location.origin:''}/api/github/webhook</p>
                <button class="primary" disabled={busy}>Salvar App</button>
              </form>
            </div>
          </details>
        </section>
        <section class="card">
          <h2>Segurança da conta</h2>
          <p>Autenticador: <b>{auth.totp_enabled?'Ativo':'Não configurado'}</b></p>
          <button type="button" onclick={()=>run(async()=>{const v=await api('/auth/totp/start','POST',{});totpSecret=v.secret;success='Adicione o segredo ao autenticador e confirme o código.'})}>Configurar autenticador</button>
          {#if totpSecret}
            <label class="field">Segredo, guarde no autenticador<input readonly value={totpSecret}/></label>
            <label class="field">Código<input bind:value={otp}/></label>
            <button type="button" onclick={()=>run(async()=>{const v=await api('/auth/totp/enable','POST',{otp});recoveryCodes=v.recovery_codes;totpSecret='';otp='';auth.totp_enabled=true})}>Confirmar autenticador</button>
          {/if}
          {#if recoveryCodes.length}<p class="warning">Códigos exibidos uma única vez. Guarde fora do servidor.</p><pre>{recoveryCodes.join('\n')}</pre>{/if}
          <h3>Exportação</h3>
          <a class="button" href="/api/export" download>Baixar dados de controle</a>
          <p class="muted">Não inclui chaves privadas ou segredos.</p>
        </section>
      </div>
      <details class="fold">
        <summary>Retenção, preço e alertas</summary>
        <form class="fold-body" onsubmit={e=>{e.preventDefault();run(async()=>{const {github_configured,github_slug,github_install_url,github_app_id,gitea_instance,agent_url,backup_configured,...v}=settings;await api('/settings','PUT',v);success='Preferências salvas.'})}}>
          <div class="thirds">
            {#each [['log_days','Registros (dias)'],['history_days','Histórico (dias)'],['audit_days','Auditoria (dias)'],['scan_days','Janela do inventário (dias)'],['scan_hours','Inventário periódico (horas)'],['org_max_slots','Teto por organização']] as [key,label]}
              <label class="field">{label}<input type="number" min="1" bind:value={settings[key]}/></label>
            {/each}
          </div>
          <div class="split tight">
            <label class="field">Preço Linux por minuto<input type="number" min="0" step="0.0001" bind:value={settings.linux_price_per_minute}/></label>
            <label class="field">Referência de preço e moeda<input bind:value={settings.price_reference}/></label>
          </div>
          <label class="field">Endereço HTTPS dos alertas<input bind:value={settings.alert_webhook}/></label>
          <button class="primary" disabled={busy}>Salvar preferências</button>
        </form>
      </details>
      <section class="card">
        <h2>Gitea</h2>
        <p class="muted">O Fleet guarda só o endereço HTTPS. O token de registro vale uma vez e não volta para a tela. O trabalho do seletor ainda pede <code>ubuntu-latest</code>; no Gitea essa etiqueta precisa existir, em geral como <code>ubuntu-latest:host</code>. Isto não cobre todo YAML do GitHub.</p>
        <form onsubmit={e=>{e.preventDefault();saveGiteaInstance()}}>
          <label class="field">Instância HTTPS<input bind:value={settings.gitea_instance} placeholder="https://git.exemplo" spellcheck="false"/></label>
          <button class="primary" disabled={busy}>Salvar instância</button>
        </form>
        {#if settings.gitea_instance}
          <h3>Inscrever runner</h3>
          <p class="muted">O token sai das configurações do Gitea e não fica gravado aqui. Os dois SHA256 vêm de dl.gitea.com/gitea-runner. A máquina baixa o binário da própria arquitetura. Confirme que não há trabalho em andamento antes de remover: o Fleet não vê o estado do trabalho no Gitea e também não apaga o runner na interface do Gitea.</p>
          <form onsubmit={e=>{e.preventDefault();registerGitea()}}>
            <label class="field">Máquina<select bind:value={giteaMachine} required><option value="">Escolha</option>{#each allMachine as machine}<option value={machine.id}>{machine.name}</option>{/each}</select></label>
            <div class="split tight">
              <label class="field">Nome<input bind:value={giteaName} required spellcheck="false"/></label>
              <label class="field">Versão<input bind:value={giteaVersion} placeholder="6.0.1" required spellcheck="false"/></label>
            </div>
            <label class="field">Etiquetas, separadas por vírgula<input bind:value={giteaLabels} spellcheck="false"/></label>
            <label class="field">Token de registro<input type="password" bind:value={giteaToken} autocomplete="off" required/></label>
            <label class="field">SHA256 Linux x64<input bind:value={giteaShaAmd64} required pattern={"[0-9a-fA-F]{64}"} spellcheck="false"/></label>
            <label class="field">SHA256 Linux ARM64<input bind:value={giteaShaArm64} required pattern={"[0-9a-fA-F]{64}"} spellcheck="false"/></label>
            <button class="primary" disabled={busy||!giteaMachine}>Inscrever</button>
          </form>
          {#each allGitea as runner (runner.id)}
            <div class="line">
              <div><b>{runner.name}</b><small>{routeMachineName(String(runner.machine||''))} · {labelOf(runner.state)} · {(runner.labels||[]).join(', ')}</small></div>
              {#if runner.state!=='removing'}<button type="button" class="danger" onclick={()=>ask('Remover este runner nesta máquina? O serviço local para. Apague o runner nas configurações do Gitea se ele ainda aparecer lá. Confirme que não há trabalho em andamento.', async()=>{await api('/gitea/runners/'+runner.id+'/remove','POST',{});await reload();success='Remoção pedida.'})}>Remover</button>{/if}
            </div>
          {/each}
          {#if noGitea}<p class="muted">Nenhum runner Gitea inscrito por aqui.</p>{/if}
        {/if}
      </section>
      <details class="fold">
        <summary>Cópias criptografadas</summary>
        <div class="fold-body">
          <p class="muted">Cópia consistente com o painel no ar. Frequência e retenção configuráveis. Bucket vazio salva nesta máquina.</p>
          <form onsubmit={e=>{e.preventDefault();configureBackup()}}>
            <div class="split tight">
              <label class="field">Endereço S3/R2<input bind:value={backupEndpoint} placeholder="https://"/></label>
              <label class="field">Bucket S3<input bind:value={backupBucket}/></label>
              <label class="field">Chave de acesso<input bind:value={backupAccess} autocomplete="off"/></label>
              <label class="field">Chave secreta<input type="password" bind:value={backupSecret}/></label>
            </div>
            <div class="split tight">
              <label class="field">Intervalo (horas)<input type="number" min="1" bind:value={backupInterval}/></label>
              <label class="field">Retenção (dias)<input type="number" min="1" bind:value={backupRetention}/></label>
            </div>
            <label class="field">Senha da cópia<input type="password" minlength="12" bind:value={backupPassword} required/></label>
            <div class="actions">
              <button class="primary" disabled={busy}>Configurar</button>
              <button type="button" onclick={()=>action('/backups/run',{})}>Executar agora</button>
            </div>
          </form>
          <p class="warning">A restauração também precisa do arquivo master.key e das chaves da CA. O kit de recuperação está na documentação.</p>
          {#each allBackup as b}<div class="line"><span>{stamp(b.created)}</span><span>{labelOf(b.status)}</span><small>{b.error||b.location}</small></div>{/each}
        </div>
      </details>
    {/if}
    {:else}
    <header>
      <div>
        <h1>Página não encontrada</h1>
        <p class="muted">Esse endereço não é uma página do painel.</p>
      </div>
    </header>
    <p class="empty"><a href="/">Voltar à visão geral</a></p>
    {/if}
  </div>
</div>
{/if}
<slot />

{#if form}
<div class="overlay">
  <div class="modal" class:wide={form==='pool'||form==='migration'||form==='logs'} role="dialog" aria-modal="true" aria-labelledby="dialog-title" tabindex="-1" use:focusDialog>
    <header class="modal-head">
      <h2 id="dialog-title">{dialogTitle(form)}</h2>
      <button type="button" class="text" aria-label="Fechar" onclick={closeForm}>Fechar</button>
    </header>
    <div class="modal-body">
      {#if form==='pool'||form==='machine'}
        <label class="field">Nome<input bind:value={editor.name}/></label>
        {#if form==='pool'}<p class="muted">Conjunto de organização exige grupo de runners restrito. Conjunto de repositório não usa grupo. As etiquetas precisam corresponder a todas as de <code>runs-on</code>. {#if editor.execution==='service'}O runner oficial fica como serviço persistente na máquina, sem Docker.{:else}A imagem deve conter o runner oficial e as ferramentas do trabalho, fixada pelo SHA256.{/if}</p>{/if}
        {#if form==='pool'}
          <div class="split tight">
            <label class="field">Instalação GitHub<select bind:value={editor.installation}>{#each allInstallation as i}<option value={i.id}>{i.owner} · #{i.id}</option>{/each}</select></label>
            <label class="field">Escopo<select bind:value={editor.scope}><option value="org">Organização</option><option value="repo">Repositório</option></select></label>
          </div>
          <label class="field">{editor.scope==='org'?'Organização':'Dono/repositório'}<input bind:value={editor.target}/></label>
          <div class="split tight">
            <label class="field">Arquitetura<select bind:value={editor.arch}><option value="amd64">Linux x64</option><option value="arm64">Linux ARM64</option></select></label>
            <label class="field">Grupo de runners{editor.scope==='org'?'':' (não usado no repositório)'}<input bind:value={editor.group}/></label>
          </div>
          <label class="field">Etiquetas separadas por vírgula<input value={editor.labels?.join(', ')} spellcheck="false" oninput={e=>editor.labels=e.currentTarget.value.split(',').map(x=>x.trim()).filter(Boolean)}/></label>
          <label class="field">Execução<select bind:value={editor.execution} onchange={()=>{if(editor.execution==='service')editor.docker_sidecar=false}}><option value="service">Serviço persistente na máquina</option><option value="container">Container temporário</option></select></label>
          {#if editor.execution==='service'}
            <p class="muted">Os SHA256 estão na página de versão do actions/runner. Os dois são obrigatórios.</p>
            <label class="field">Versão do actions/runner<input bind:value={editor.runner_version} placeholder="2.321.0" required/></label>
            <label class="field">SHA256 Linux x64<input bind:value={editor.runner_sha256_amd64} required pattern="[0-9a-fA-F]{64}" spellcheck="false"/></label>
            <label class="field">SHA256 Linux ARM64<input bind:value={editor.runner_sha256_arm64} required pattern="[0-9a-fA-F]{64}" spellcheck="false"/></label>
          {:else}
            <label class="field">Imagem de execução com SHA256<input bind:value={editor.image} placeholder="nome@sha256:" required spellcheck="false"/></label>
          {/if}
          <fieldset class="choices">
            <legend>Máquinas</legend>
            {#each localMachine as m}
              <label class="choice"><input type="checkbox" checked={Array.isArray(editor.machines)&&editor.machines.includes(m.id)} onchange={()=>toggleMachine(String(m.id))}/> {m.name} · {archLabel(m.arch)}</label>
            {/each}
            {#if noLocalMachine}<p class="muted">Instale um runner antes de salvar o conjunto.</p>{/if}
          </fieldset>
          <label class="choice"><input type="checkbox" bind:checked={editor.enabled}/> Conjunto ativo</label>
          <label class="choice"><input type="checkbox" bind:checked={editor.trusted}/> Este conjunto só executa código que eu confio.</label>
          <details class="fold" open={!!editor.spot}>
            <summary>Limites, peso e capacidade extra</summary>
            <div class="fold-body">
              <div class="thirds">
                <label class="field">Vagas mínimas<input type="number" min="0" bind:value={editor.min}/></label>
                <label class="field">Vagas máximas<input type="number" min="1" bind:value={editor.max}/></label>
                <label class="field">Peso de capacidade<input type="number" min="1" bind:value={editor.weight}/></label>
              </div>
              {#if editor.execution!=='service'}
                <label class="choice"><input type="checkbox" bind:checked={editor.docker_sidecar}/> Docker isolado por trabalho (somente máquina dedicada)</label>
                {#if editor.docker_sidecar}
                  <label class="field">Imagem do serviço Docker fixada pelo SHA256<input bind:value={editor.docker_image} spellcheck="false"/></label>
                  <p class="warning">Processo auxiliar privilegiado dentro do Docker sem root. Reserve 2 ou mais CPUs e 2048 MB ou mais.</p>
                {/if}
              {/if}
              <button type="button" onclick={toggleSpot}>{editor.spot?'Remover EC2 Spot':'Usar EC2 Spot'}</button>
              {#if editor.spot}
                <p class="warning">O Fleet cria e encerra EC2 e pode gerar custos. Requer permissões AWS no processo do servidor, AMI, sub-redes, grupos de segurança e perfil de instância configurados por você. Interrupções podem perder trabalhos ativos.</p>
                <div class="split tight">
                  <label class="field">Região AWS<input bind:value={editor.spot.region} placeholder="us-east-1"/></label>
                  <label class="field">AMI<input bind:value={editor.spot.image_id} placeholder="ami-"/></label>
                </div>
                <label class="field">Preparação da AMI<select bind:value={editor.spot.image_mode}><option value="bootstrap">Instalar na inicialização, com pacotes e Docker sem root</option><option value="prebaked">AMI preparada, agente e Docker já disponíveis</option></select></label>
                <label class="field">Sub-redes<input value={editor.spot.subnet_ids.join(', ')} oninput={e=>editor.spot.subnet_ids=e.currentTarget.value.split(',').map((x:string)=>x.trim()).filter(Boolean)}/></label>
                <label class="field">Grupos de segurança<input value={editor.spot.security_group_ids.join(', ')} oninput={e=>editor.spot.security_group_ids=e.currentTarget.value.split(',').map((x:string)=>x.trim()).filter(Boolean)}/></label>
                <label class="field">Perfil de instância IAM<input bind:value={editor.spot.instance_profile}/></label>
                <label class="field">Tipos Spot<input value={editor.spot.spot_instance_types.join(', ')} oninput={e=>editor.spot.spot_instance_types=e.currentTarget.value.split(',').map((x:string)=>x.trim()).filter(Boolean)}/></label>
                <label class="field">Tipos sob demanda, se o Spot faltar<input value={editor.spot.on_demand_instance_types.join(', ')} oninput={e=>editor.spot.on_demand_instance_types=e.currentTarget.value.split(',').map((x:string)=>x.trim()).filter(Boolean)}/></label>
                <div class="thirds">
                  <label class="field">Vagas por máquina<input type="number" min="1" max="32" bind:value={editor.spot.slots_per_machine}/></label>
                  <label class="field">Máximo de máquinas Spot<input type="number" min="1" max="100" bind:value={editor.spot.max_machines}/></label>
                  <label class="field">Minutos ociosa antes de encerrar<input type="number" min="1" max="1440" bind:value={editor.spot.idle_minutes}/></label>
                </div>
                <div class="split tight">
                  <label class="field">Volume raiz (GiB)<input type="number" min="20" max="2048" bind:value={editor.spot.root_volume_gib}/></label>
                  <label class="field">Segundos antes da reserva sob demanda<input type="number" min="0" max="3600" bind:value={editor.spot.fallback_after_seconds}/></label>
                </div>
              {/if}
            </div>
          </details>
        {:else}
          <label class="field">Vagas máximas da máquina<input type="number" min="1" bind:value={editor.max_slots}/></label>
          <label class="choice"><input type="checkbox" bind:checked={editor.shared}/> Máquina compartilhada com outros serviços</label>
          <div class="thirds">
            <label class="field">Fuso horário<input bind:value={editor.timezone}/></label>
            <label class="field">Hora inicial<input type="number" min="0" max="23" bind:value={editor.start_hour}/></label>
            <label class="field">Hora final<input type="number" min="0" max="23" bind:value={editor.end_hour}/></label>
          </div>
          <p class="muted">Horas iguais permitem execução em qualquer horário.</p>
        {/if}
        <div class="thirds">
          <label class="field">{form==='pool'?'CPU por trabalho':'CPU disponível'}<input type="number" min="0.1" step="0.1" bind:value={editor.cpu}/></label>
          <label class="field">Memória (MB)<input type="number" min="256" bind:value={editor.memory_mb}/></label>
          <label class="field">Orçamento de disco (MB)<input type="number" min="512" bind:value={editor.disk_mb}/></label>
        </div>
      {:else if form==='enrollment'&&enrollment}
        <ol class="steps">
          <li>
            <p>Copie o código. Vale 15 minutos e uma vez.</p>
            <label class="field">Código, uma vez, 15 minutos<input readonly value={enrollment.code}/></label>
            <button type="button" onclick={copyCode}>Copiar código</button>
          </li>
          <li>
            <p>Cole o comando. Se a sessão não for root, o instalador pede a senha do sudo. Se o sudo não puder executar o instalador, ele pede a senha de root. Depois pede o código. Se esta máquina já tem um agente, ele pergunta se atualiza esse agente ou se apaga a identidade para cadastrar outro. Um PC tem um agente, e esse agente roda vários runners até as vagas. Não coloque o código no comando.</p>
            <pre>{enrollmentCommand(String(enrollment.server||''))}</pre>
            <button type="button" class="primary" onclick={copyEnrollment}>Copiar comando</button>
          </li>
          <li>
            <p>O estado aparece aqui. Não precisa adivinhar pelo terminal.</p>
            {#if noArrived}
              <p>Aguardando a máquina. Quando o terminal terminar, o nome e o estado entram nesta lista.</p>
            {:else}
              {#each arrivedMachines as machine (machine.id)}
                <p class:success={machine.state==='online'} class:error={machine.state!=='online'}>{machine.name}: {labelOf(machine.state)}. {machine.state==='online'?'Conectada.':'Cadastrou, ainda sem contato.'} Último contato: {stamp(machine.last_seen)}.</p>
              {/each}
              <a class="button" href="/maquinas" onclick={() => { form = ''; }}>Ver em Máquinas</a>
            {/if}
          </li>
        </ol>
        <p class="muted">Debian, Ubuntu, Rocky e as outras distros usam este comando. O instalador escolhe os pacotes.</p>
      {:else if form==='group'}
        <p class="muted">Cria um grupo no GitHub limitado aos repositórios privados selecionados. Use o nome no conjunto da organização.</p>
        <label class="field">Organização<input bind:value={groupOrganization}/></label>
        <label class="field">Nome do grupo<input bind:value={groupName}/></label>
        <fieldset class="choices">
          <legend>Repositórios privados</legend>
          {#each privateRepository as r}
            <label class="choice"><input type="checkbox" checked={groupRepos.includes(Number(r.id))} onchange={()=>toggleRepo(Number(r.id))}/> {r.full_name}</label>
          {/each}
          {#if noPrivateRepository}<p class="muted">Nenhum repositório privado neste inventário.</p>{/if}
        </fieldset>
        <button type="button" class="primary" disabled={busy||!groupRepos.length} onclick={()=>run(async()=>{await api('/github/groups','POST',{installation:Number(selectedInstallation),organization:groupOrganization,name:groupName,repositories:groupRepos});form='';success='Grupo criado; inventário solicitado.'})}>Criar grupo no GitHub</button>
      {:else if form==='ssh'}
        <p class="muted">Use somente IP privado ou Tailscale. O servidor precisa alcançar a porta SSH. Confirme o SHA256 do servidor por outro canal. A chave privada e a senha de root valem só nesta requisição e não são gravadas. O usuário pode ser root, ter <code>sudo -n</code>, ou informar a senha para <code>su -</code>. Conjunto em container ainda precisa de Docker sem root. Este fluxo não cria uma EC2.</p>
        <form onsubmit={e=>{e.preventDefault();const secret=rootPassword;rootPassword='';run(async()=>{await api('/bootstrap/ssh','POST',{host:sshHost,port:22,user:sshUser,private_key:sshKey,root_password:secret,fingerprint,name:machineName});sshKey='';form='';success='Agente instalado. Em Máquinas, use Verificar.'})}}>
          <div class="split tight">
            <label class="field">IP privado<input bind:value={sshHost} required/></label>
            <label class="field">Usuário SSH<input bind:value={sshUser} required/></label>
          </div>
          <label class="field">Nome da máquina<input bind:value={machineName} required/></label>
          <label class="field">SHA256 do servidor<input bind:value={fingerprint} required spellcheck="false"/></label>
          <label class="field">Chave privada SSH temporária<textarea rows="5" bind:value={sshKey} required spellcheck="false"></textarea></label>
          <label class="field">Senha de root para su - (opcional)<input type="password" bind:value={rootPassword} autocomplete="off"/></label>
          <button class="primary" disabled={busy}>Instalar agente</button>
        </form>
      {:else if form==='migration'&&migrationPreview}
        <p class="warning">{migrationRoute?'O pedido de alteração insere o trabalho fleet. As máquinas entram se estiverem no ar; se não, vale a primeira etiqueta hospedada ligada. Desligar uma etiqueta depois não pede outro pedido.':'Revise o destino antes de abrir o pedido. Esta alteração troca a linha runs-on de forma permanente.'}</p>
        <div class="split tight">
          <div><h3>Antes</h3><pre>{migrationPreview.before}</pre></div>
          <div><h3>Depois</h3><pre>{migrationPreview.after}</pre></div>
        </div>
        <button type="button" class="primary" disabled={busy} onclick={createPR}>Criar pedido com esta alteração</button>
      {:else if form==='logs'}
        <pre>{logs}</pre>
      {:else if form==='agent-command'}
        <p>Rode isto na máquina, como root. O registro do runner precisa já ter saído. Identidade, registros e <code>/var/lib/fleet-runner</code> ficam.</p>
        <pre>{agentCommand}</pre>
        <button type="button" onclick={copyAgentCommand}>Copiar comando</button>
      {/if}
    </div>
    {#if form==='pool'||form==='machine'}
      <footer class="modal-foot"><button type="button" class="primary" disabled={busy} onclick={saveForm}>Salvar configuração</button></footer>
    {/if}
  </div>
</div>
{/if}

{#if elevation}
<div class="overlay front">
  <div class="modal" role="dialog" aria-modal="true" aria-labelledby="elevation-title" tabindex="-1" use:focusDialog>
    <header class="modal-head"><h2 id="elevation-title">Confirme a senha</h2></header>
    <form class="modal-body" onsubmit={e=>{e.preventDefault();confirmPassword()}}>
      <p class="muted">Só para esta ação.</p>
      <label class="field">Senha<input type="password" bind:value={elevatedPassword} required/></label>
      {#if auth.totp_enabled}<label class="field">Código do autenticador<input bind:value={elevatedOTP} autocomplete="one-time-code"/></label>{/if}
      <div class="actions">
        <button class="primary" disabled={busy}>Continuar</button>
        <button type="button" onclick={()=>{elevation=false;afterElevation=null;elevatedPassword='';elevatedOTP='';error=''}}>Cancelar</button>
      </div>
    </form>
  </div>
</div>
{/if}

{#if confirmText}
<div class="overlay confirm">
  <div class="modal" role="dialog" aria-modal="true" aria-labelledby="confirm-title" tabindex="-1" use:focusDialog>
    <header class="modal-head"><h2 id="confirm-title">Confirmar</h2></header>
    <div class="modal-body">
      <p>{confirmText}</p>
      <div class="actions">
        <button type="button" class="primary" disabled={busy} onclick={()=>confirmRun&&confirmRun()}>Continuar</button>
        <button type="button" onclick={()=>{confirmText='';confirmRun=null;error=''}}>Cancelar</button>
      </div>
    </div>
  </div>
</div>
{/if}

{#if error || success}
  <div class="toasts" use:portal>
    {#if error}<div class="toast error" role="alert"><span>{error}</span><button type="button" onclick={() => { error = ''; }}>Fechar</button></div>{/if}
    {#if success}<div class="toast success" role="status"><span>{success}</span><button type="button" onclick={() => { success = ''; }}>Fechar</button></div>{/if}
  </div>
{/if}

<style>
:global(*){box-sizing:border-box}
:global(html){color-scheme:light}
:global(body){margin:0;background:var(--bg);color:var(--ink);font:15px/1.5 var(--font)}
:root{
  --bg:#f3f0e8;--surface:#fffdf8;--surface-hover:#f6f1e8;--ink:#1c1915;--muted:#5e584e;--line:#e4ddd0;
  --accent:#1c1915;--accent-hover:#2c2824;--on-accent:#fffdf8;
  --good:#145c3a;--good-bg:#e7f5ee;--good-line:#cfe6da;
  --bad:#8f2d2d;--bad-bg:#f8e8e4;--bad-line:#e7c8c4;
  --warn:#7a4e12;--warn-bg:#f8efd8;
  --sidebar:#1c1915;--sidebar-ink:#f6f1e8;--sidebar-muted:#d4cdc2;--sidebar-hover:#2a2622;
  --badge-bg:#f0ebe3;--offline:#a15c32;--live:#8fceb0;--overlay:#1c1915b8;
  --radius:8px;--control:40px;--motion:1s;
  --font:ui-sans-serif,"Segoe UI",sans-serif;--mono:ui-monospace,"SFMono-Regular",monospace;
  --shadow:0 24px 60px #1c191529
}
:global(button),:global(input),:global(textarea),:global(select){font:inherit;color:inherit}
:global(button), .button{min-height:var(--control);padding:0 14px;border:1px solid var(--line);border-radius:var(--radius);background:var(--surface);color:var(--ink);cursor:pointer;text-decoration:none;display:inline-flex;align-items:center;justify-content:center;gap:8px}
:global(button:hover), .button:hover{background:var(--surface-hover)}
:global(button:focus-visible), :global(input:focus-visible), :global(select:focus-visible), :global(textarea:focus-visible), :global(a:focus-visible){outline:2px solid var(--ink);outline-offset:2px}
:global(button:disabled){opacity:.45;cursor:not-allowed}
.primary{background:var(--accent);color:var(--on-accent);border-color:var(--accent)}
.primary:hover{background:var(--accent-hover)}
.danger{color:var(--bad);border-color:var(--bad-line);background:var(--surface)}
.text{background:none;border:0;padding:8px 0;min-height:var(--control);color:var(--muted);text-decoration:underline;text-underline-offset:3px}
:global(input),:global(textarea),:global(select){width:100%;min-height:var(--control);padding:8px 10px;border:1px solid var(--line);border-radius:var(--radius);background:var(--surface)}
:global(textarea){min-height:96px;resize:vertical}
:global(h1){font-size:28px;line-height:1.2;font-weight:650;margin:0;letter-spacing:-.03em}
:global(h2){font-size:18px;line-height:1.3;font-weight:650;margin:0}
:global(h3){font-size:15px;margin:18px 0 8px}
:global(p){margin:8px 0}
:global(small){display:block;color:var(--muted);font-size:13px}
:global(a){color:var(--ink)}
:global(pre),:global(code){font-family:var(--mono)}
:global(pre){white-space:pre-wrap;overflow-wrap:anywhere;background:var(--surface-hover);border:1px solid var(--line);padding:12px;border-radius:var(--radius);font-size:12.5px;max-height:420px;overflow:auto}
:global(code){font-size:.92em}
.wordmark{margin:0 0 18px;font-weight:650;letter-spacing:-.03em}
.muted{color:var(--muted)}
.gate{min-height:100vh;width:min(1280px,100%);margin-inline:auto;display:grid;grid-template-columns:minmax(320px,440px) minmax(0,1fr)}
.gate-brand{background:var(--sidebar);color:var(--sidebar-ink);padding:48px 36px;display:flex;flex-direction:column;justify-content:center;gap:12px}
.gate-brand p{max-width:28ch;margin:0;color:var(--sidebar-muted)}
.gate-brand .wordmark{color:var(--sidebar-ink);font-size:28px;margin:0}
.gate-form{display:grid;place-items:center;padding:24px}
.gate-card{width:min(420px,100%)}
.gate-card form{display:flex;flex-direction:column;width:100%}
.gate-card form>.text,.gate-card form>.primary{align-self:flex-start}
.shell{display:flex;min-height:100vh}
aside{width:232px;flex:none;background:var(--sidebar);color:var(--sidebar-ink);padding:22px 14px;display:flex;flex-direction:column;position:sticky;top:0;height:100vh}
aside .wordmark{padding:0 10px}
nav{display:flex;flex-direction:column;gap:2px}
nav a{display:flex;align-items:center;justify-content:space-between;width:100%;border:0;border-radius:var(--radius);background:transparent;color:var(--sidebar-muted);min-height:var(--control);padding:0 10px;text-align:left;text-decoration:none}
nav a:hover,nav a[aria-current="page"]{background:var(--sidebar-hover);color:var(--sidebar-ink)}
nav a:focus-visible{outline-color:var(--sidebar-ink)}
.count{min-width:18px;height:18px;padding:0 5px;border-radius:99px;background:var(--warn-bg);color:var(--warn);font-size:12px;display:inline-flex;align-items:center;justify-content:center}
.live{margin-top:auto;color:var(--sidebar-muted);font-size:13px;padding:12px 10px 0}
.dot{width:8px;height:8px;border-radius:50%;background:var(--offline);display:inline-block;margin-right:8px}
.dot.connected{background:var(--live)}
.stage{flex:1;min-width:0;padding:28px 32px 64px}
.stage>*:not(.progress){width:100%;max-width:1120px;margin-inline:auto}
.progress{height:2px;margin:-28px -32px 26px}
.progress.on{background:var(--line);position:relative;overflow:hidden}
.progress.on::after{content:"";position:absolute;inset:0 auto 0 0;width:35%;background:var(--ink);animation:slide var(--motion) ease-in-out infinite}
@keyframes slide{from{transform:translateX(-120%)}to{transform:translateX(320%)}}
header{display:flex;justify-content:space-between;gap:16px;align-items:flex-end;margin-bottom:22px}
.header-actions,.actions{display:flex;gap:8px;align-items:center}
.wrap{flex-wrap:wrap}
.card{background:var(--surface);border:1px solid var(--line);border-radius:var(--radius);padding:18px 18px 8px;margin-bottom:16px}
.callout{background:var(--surface);border:1px solid var(--ink);border-radius:var(--radius);padding:22px;margin-bottom:16px}
.callout p{max-width:62ch}
.meters{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin:0 0 16px;padding:0}
.meters div{background:var(--surface);border:1px solid var(--line);border-radius:var(--radius);padding:12px 14px}
.meters dt{color:var(--muted);font-size:12px}
.meters dd{margin:4px 0 0;font-size:26px;font-weight:650;letter-spacing:-.03em;font-variant-numeric:tabular-nums}
.meters dd span{font-size:16px;color:var(--muted);font-weight:500}
.meters.compact{grid-template-columns:repeat(3,minmax(0,1fr));margin:8px 0}
.meters.compact div{background:transparent;border:0;padding:0}
.meters.compact dd{font-size:18px}
.split{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}
.split.tight{gap:12px;margin-bottom:8px}
.thirds{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px}
.toolbar{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:12px}
.toolbar.align-end{align-items:flex-end}
.toolbar.align-end .field{margin:0}
.toolbar h2{margin:0}
.grow{flex:1}
.search{max-width:280px}
.line{display:flex;justify-content:space-between;gap:12px;align-items:center;padding:12px 0;border-top:1px solid var(--line)}
.line:first-of-type{border-top:0}
.cards{display:grid;grid-template-columns:repeat(auto-fill,minmax(280px,1fr));gap:16px}
.badge{display:inline-flex;align-items:center;min-height:24px;padding:0 8px;border-radius:99px;background:var(--badge-bg);color:var(--ink);font-size:12px;white-space:nowrap}
.badge.good{background:var(--good-bg);color:var(--good)}
.badge.bad{background:var(--bad-bg);color:var(--bad)}
.badge.warn{background:var(--warn-bg);color:var(--warn)}
.chips{display:flex;flex-wrap:wrap;gap:6px;margin:8px 0}
.field{display:flex;flex-direction:column;gap:6px;font-size:13px;font-weight:600;margin:12px 0}
.choice{display:flex;flex-direction:row;align-items:center;gap:8px;font-weight:500;margin:8px 0}
.choice input{width:18px;min-height:18px;margin:0}
.choices{border:0;margin:12px 0;padding:0}
.choices legend{font-size:13px;font-weight:600;padding:0}
.lead{color:var(--muted);margin-top:0}
.empty{border:1px solid var(--line);border-radius:var(--radius);padding:28px 18px;color:var(--muted);background:var(--surface)}
.audit-list{display:flex;flex-direction:column;gap:10px}
.audit-item{display:grid;grid-template-columns:minmax(0,1fr) auto;grid-template-areas:"main badge" "facts facts" "note note";gap:8px 16px;align-items:center;background:var(--surface);border:1px solid var(--line);border-left:4px solid var(--badge-bg);border-radius:var(--radius);padding:14px 16px}
.audit-item.good{border-left-color:var(--good)}
.audit-item.bad{border-left-color:var(--bad)}
.audit-item.warn{border-left-color:var(--warn)}
.audit-main{grid-area:main}
.audit-item>.badge{grid-area:badge;justify-self:end}
.audit-item h2{font-size:16px}
.when{margin:2px 0 0;color:var(--muted);font-size:13px;font-variant-numeric:tabular-nums}
.facts{grid-area:facts;display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px 16px;margin:4px 0 0}
.facts dt{margin:0;font-size:12px;font-weight:600;color:var(--muted)}
.facts dd{margin:2px 0 0;overflow-wrap:anywhere}
.audit-note{grid-area:note;margin:0;color:var(--muted);font-size:13px;overflow-wrap:anywhere}
.table-wrap{overflow:auto;padding-bottom:8px}
table{border-collapse:collapse;width:100%;text-align:left;font-size:14px}
th{font-size:12px;font-weight:600;color:var(--muted);text-align:left}
th,td{padding:10px 12px;border-bottom:1px solid var(--line);vertical-align:top}
.notice{border:1px solid var(--line);border-radius:var(--radius);padding:12px 14px;margin-bottom:12px;background:var(--surface);display:flex;justify-content:space-between;gap:12px;align-items:flex-start;flex-wrap:wrap}
.toasts{position:fixed;z-index:80;left:16px;right:16px;bottom:16px;display:flex;flex-direction:column;align-items:center;gap:8px;pointer-events:none}
.toast{pointer-events:auto;width:min(440px,100%);display:flex;justify-content:space-between;align-items:flex-start;gap:12px;padding:12px 14px;border:1px solid var(--line);border-radius:var(--radius);background:var(--surface);box-shadow:var(--shadow)}
.toast span{padding-top:6px}
.toast.error{background:var(--bad-bg);border-color:var(--bad-line);color:var(--bad)}
.toast.success{background:var(--good-bg);border-color:var(--good-line);color:var(--good)}
.toast button{background:transparent;border:0;color:inherit;min-height:32px;padding:4px;text-decoration:underline}
.error{color:var(--bad)}
.success{color:var(--good)}
p.warning{background:var(--warn-bg);color:var(--warn);border-radius:var(--radius);padding:10px 12px}
small.warning{color:var(--warn)}
.fold{border:1px solid var(--line);border-radius:var(--radius);background:var(--surface);margin-bottom:16px}
.fold summary{cursor:pointer;padding:14px 16px;font-weight:650}
.fold-body{padding:0 16px 16px}
.overlay{position:fixed;inset:0;background:var(--overlay);display:flex;align-items:flex-start;justify-content:center;padding:24px;z-index:20;overflow:auto}
.overlay.front{z-index:30}
.overlay.confirm{z-index:40}
.modal{width:min(560px,100%);background:var(--surface);color:var(--ink);border-radius:var(--radius);box-shadow:var(--shadow);margin:auto;max-height:min(92vh,900px);display:flex;flex-direction:column;outline:none}
.modal.wide{width:min(880px,100%)}
.modal-head,.modal-foot{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:16px 18px}
.modal-foot{border-top:1px solid var(--line);justify-content:flex-end}
.modal-body{overflow:auto;padding:0 18px 18px}
ol{padding-left:18px}
ol li{margin:8px 0}
ol.steps{margin:0 0 12px}
ol.steps li{margin:0 0 16px}
ol.steps li p{margin:0 0 8px}
@media (prefers-reduced-motion:reduce){.progress.on::after{animation:none;width:100%}}
@media (max-width:1100px){.split,.meters{grid-template-columns:1fr 1fr}.stage{padding:22px}}
@media (max-width:760px){
  .gate{grid-template-columns:1fr}
  .gate-brand{padding:28px 20px 22px;min-height:0}
  .shell{display:block}
  aside{position:relative;width:100%;height:auto;padding:14px}
  nav{flex-direction:row;overflow-x:auto;gap:6px}
  nav a{white-space:nowrap}
  .live{margin-top:12px}
  .stage{padding:18px 14px 48px}
  .progress{margin:-18px -14px 16px}
  header{flex-direction:column;align-items:stretch}
  .header-actions{flex-wrap:wrap}
  .meters,.thirds,.split,.split.tight,.facts{grid-template-columns:1fr}
  .audit-item{grid-template-columns:1fr;grid-template-areas:"main" "badge" "facts" "note"}
  .audit-item>.badge{justify-self:start}
  .line{flex-wrap:wrap}
  .search{max-width:none;width:100%}
  :global(h1){font-size:24px}
}
</style>
