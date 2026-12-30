import{Bn as e,Cr as t,Mn as n,Pr as r,Rn as i,Ur as a,ai as o,jn as s,or as c}from"./index-index-9VMs3OHX.js";import{t as l}from"./locales-BABI2xBD.js";import{E as u}from"./common-BH-5Z0UW.js";import{n as d,t as f}from"./css-NreC6ObP.js";import{t as p}from"./css-VOaRGRNE.js";import{o as m}from"./upload-CA0xyi-Q.js";import"./locales-BgJyIhS3.js";import{t as h}from"./_plugin-vue_export-helper-7EB_nRH4.js";import"./page-_hJSAI4F.js";import"./components-Bquw-AIW.js";var g={class:`font-medium`},_={class:`flex items-center gap-5`},v={class:`text-sm`},y={class:`font-medium`},b={class:`mt-1 break-all`,style:{color:`var(--el-text-color-secondary)`}},x={class:`font-medium`},S={class:`mt-3 text-sm`},C={class:`font-medium`},w={class:`mt-1 break-all`,style:{color:`var(--el-text-color-secondary)`}},T={class:`font-medium`},E={class:`flex items-center gap-5`},D={class:`text-sm`},O={class:`font-medium`},k={class:`mt-1 break-all`,style:{color:`var(--el-text-color-secondary)`}},A={class:`font-medium`},j={class:`mt-2 text-sm`,style:{color:`var(--el-text-color-secondary)`}},M={class:`font-medium`},N=h(e({__name:`index`,setup(e){let h=r(``),N=r([]),P=r(`/upload/default-avatar.webp`),F=r(`/upload/default-avatar.webp`);return(e,r)=>(c(),n(a(u),{description:a(l)(`demo.widgets.image-selector.desc`),title:a(l)(`demo.widgets.image-selector.title`)},{default:t(()=>[i(a(p),{class:`mb-4`,shadow:`never`},{header:t(()=>[s(`span`,g,`1. `+o(a(l)(`demo.widgets.image-selector.single_mode`)),1)]),default:t(()=>[s(`div`,_,[i(a(m),{modelValue:h.value,"onUpdate:modelValue":r[0]||(r[0]=e=>h.value=e),accept:`image/*`,"object-type":`default`,shape:`circle`,size:`medium`},null,8,[`modelValue`]),s(`div`,v,[s(`div`,y,o(a(l)(`demo.widgets.image-selector.selected`))+`: `,1),s(`div`,b,o(h.value||a(l)(`demo.widgets.image-selector.not_selected`)),1)])])]),_:1}),i(a(p),{class:`mb-4`,shadow:`never`},{header:t(()=>[s(`span`,x,`2. `+o(a(l)(`demo.widgets.image-selector.multiple_mode`)),1)]),default:t(()=>[i(a(m),{modelValue:N.value,"onUpdate:modelValue":r[1]||(r[1]=e=>N.value=e),accept:`image/*`,"object-type":`default`,multiple:!0,shape:`square`,size:`small`},null,8,[`modelValue`]),s(`div`,S,[s(`div`,C,o(a(l)(`demo.widgets.image-selector.selected`))+` (`+o(N.value.length)+` `+o(a(l)(`demo.widgets.image-selector.count`))+`): `,1),s(`div`,w,o(N.value.length>0?N.value.join(`, `):a(l)(`demo.widgets.image-selector.not_selected`)),1)])]),_:1}),i(a(p),{class:`mb-4`,shadow:`never`},{header:t(()=>[s(`span`,T,`3. `+o(a(l)(`demo.widgets.image-selector.large_single`)),1)]),default:t(()=>[s(`div`,E,[i(a(m),{modelValue:P.value,"onUpdate:modelValue":r[2]||(r[2]=e=>P.value=e),accept:`image/*`,"object-type":`default`,shape:`square`,size:`large`},null,8,[`modelValue`]),s(`div`,D,[s(`div`,O,o(a(l)(`demo.widgets.image-selector.selected`))+`: `,1),s(`div`,k,o(P.value||a(l)(`demo.widgets.image-selector.not_selected`)),1)])])]),_:1}),i(a(p),{class:`mb-4`,shadow:`never`},{header:t(()=>[s(`span`,A,`4. `+o(a(l)(`demo.widgets.image-selector.disabled`)),1)]),default:t(()=>[i(a(m),{modelValue:F.value,"onUpdate:modelValue":r[3]||(r[3]=e=>F.value=e),accept:`image/*`,"object-type":`default`,disabled:!0,shape:`circle`,size:`medium`},null,8,[`modelValue`]),s(`div`,j,o(a(l)(`demo.widgets.image-selector.disabled_tip`)),1)]),_:1}),i(a(p),{shadow:`never`},{header:t(()=>[s(`span`,M,`5. `+o(a(l)(`demo.widgets.image-selector.code_example`)),1)]),default:t(()=>[i(a(d),null,{default:t(()=>[i(a(f),{label:a(l)(`demo.widgets.image-selector.single`)},{default:t(()=>[...r[4]||(r[4]=[s(`pre`,{class:`code-block`},[s(`code`,null,`<ImageSelector
  v-model="singleValue"
  accept="image/*"
  object-type="default"
  shape="circle"
  size="medium"
/>`)],-1)])]),_:1},8,[`label`]),i(a(f),{label:a(l)(`demo.widgets.image-selector.multiple`)},{default:t(()=>[...r[5]||(r[5]=[s(`pre`,{class:`code-block`},[s(`code`,null,`<ImageSelector
  v-model="multipleValue"
  accept="image/*"
  object-type="default"
  :multiple="true"
  shape="square"
  size="small"
/>`)],-1)])]),_:1},8,[`label`]),i(a(f),{label:a(l)(`demo.widgets.image-selector.large`)},{default:t(()=>[...r[6]||(r[6]=[s(`pre`,{class:`code-block`},[s(`code`,null,`<ImageSelector
  v-model="defaultSingleValue"
  accept="image/*"
  object-type="default"
  shape="square"
  size="large"
/>`)],-1)])]),_:1},8,[`label`]),i(a(f),{label:a(l)(`demo.widgets.image-selector.disabled`)},{default:t(()=>[...r[7]||(r[7]=[s(`pre`,{class:`code-block`},[s(`code`,null,`<ImageSelector
  v-model="disabledValue"
  accept="image/*"
  object-type="default"
  :disabled="true"
  shape="circle"
  size="medium"
/>`)],-1)])]),_:1},8,[`label`])]),_:1})]),_:1})]),_:1},8,[`description`,`title`]))}}),[[`__scopeId`,`data-v-2b3d8b9b`]]);export{N as default};