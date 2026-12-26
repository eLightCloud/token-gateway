// 控制台原型与公开目录使用同一组本地图标，支持直接打开 HTML。
document.getElementById("i-box").ownerSVGElement.insertAdjacentHTML(
  "beforeend",
  `
    <!-- @lobehub/icons
MIT License

Copyright (c) 2023 LobeHub

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
    -->
    <symbol id="logo-DeepSeek" viewBox="0 0 24 24"><title>DeepSeek</title><path d="M23.748 4.482c-.254-.124-.364.113-.512.234-.051.039-.094.09-.137.136-.372.397-.806.657-1.373.626-.829-.046-1.537.214-2.163.848-.133-.782-.575-1.248-1.247-1.548-.352-.156-.708-.311-.955-.65-.172-.241-.219-.51-.305-.774-.055-.16-.11-.323-.293-.35-.2-.031-.278.136-.356.276-.313.572-.434 1.202-.422 1.84.027 1.436.633 2.58 1.838 3.393.137.093.172.187.129.323-.082.28-.18.552-.266.833-.055.179-.137.217-.329.14a5.526 5.526 0 01-1.736-1.18c-.857-.828-1.631-1.742-2.597-2.458a11.365 11.365 0 00-.689-.471c-.985-.957.13-1.743.388-1.836.27-.098.093-.432-.779-.428-.872.004-1.67.295-2.687.684a3.055 3.055 0 01-.465.137 9.597 9.597 0 00-2.883-.102c-1.885.21-3.39 1.102-4.497 2.623C.082 8.606-.231 10.684.152 12.85c.403 2.284 1.569 4.175 3.36 5.653 1.858 1.533 3.997 2.284 6.438 2.14 1.482-.085 3.133-.284 4.994-1.86.47.234.962.327 1.78.397.63.059 1.236-.03 1.705-.128.735-.156.684-.837.419-.961-2.155-1.004-1.682-.595-2.113-.926 1.096-1.296 2.746-2.642 3.392-7.003.05-.347.007-.565 0-.845-.004-.17.035-.237.23-.256a4.173 4.173 0 001.545-.475c1.396-.763 1.96-2.015 2.093-3.517.02-.23-.004-.467-.247-.588zM11.581 18c-2.089-1.642-3.102-2.183-3.52-2.16-.392.024-.321.471-.235.763.09.288.207.486.371.739.114.167.192.416-.113.603-.673.416-1.842-.14-1.897-.167-1.361-.802-2.5-1.86-3.301-3.307-.774-1.393-1.224-2.887-1.298-4.482-.02-.386.093-.522.477-.592a4.696 4.696 0 011.529-.039c2.132.312 3.946 1.265 5.468 2.774.868.86 1.525 1.887 2.202 2.891.72 1.066 1.494 2.082 2.48 2.914.348.292.625.514.891.677-.802.09-2.14.11-3.054-.614zm1-6.44a.306.306 0 01.415-.287.302.302 0 01.2.288.306.306 0 01-.31.307.303.303 0 01-.304-.308zm3.11 1.596c-.2.081-.399.151-.59.16a1.245 1.245 0 01-.798-.254c-.274-.23-.47-.358-.552-.758a1.73 1.73 0 01.016-.588c.07-.327-.008-.537-.239-.727-.187-.156-.426-.199-.688-.199a.559.559 0 01-.254-.078c-.11-.054-.2-.19-.114-.358.028-.054.16-.186.192-.21.356-.202.767-.136 1.146.016.352.144.618.408 1.001.782.391.451.462.576.685.914.176.265.336.537.445.848.067.195-.019.354-.25.452z" fill="#4D6BFE"></path></symbol>
    <symbol id="logo-Qwen" viewBox="0 0 24 24"><title>Qwen</title><path d="M12.604 1.34c.393.69.784 1.382 1.174 2.075a.18.18 0 00.157.091h5.552c.174 0 .322.11.446.327l1.454 2.57c.19.337.24.478.024.837-.26.43-.513.864-.76 1.3l-.367.658c-.106.196-.223.28-.04.512l2.652 4.637c.172.301.111.494-.043.77-.437.785-.882 1.564-1.335 2.34-.159.272-.352.375-.68.37-.777-.016-1.552-.01-2.327.016a.099.099 0 00-.081.05 575.097 575.097 0 01-2.705 4.74c-.169.293-.38.363-.725.364-.997.003-2.002.004-3.017.002a.537.537 0 01-.465-.271l-1.335-2.323a.09.09 0 00-.083-.049H4.982c-.285.03-.553-.001-.805-.092l-1.603-2.77a.543.543 0 01-.002-.54l1.207-2.12a.198.198 0 000-.197 550.951 550.951 0 01-1.875-3.272l-.79-1.395c-.16-.31-.173-.496.095-.965.465-.813.927-1.625 1.387-2.436.132-.234.304-.334.584-.335a338.3 338.3 0 012.589-.001.124.124 0 00.107-.063l2.806-4.895a.488.488 0 01.422-.246c.524-.001 1.053 0 1.583-.006L11.704 1c.341-.003.724.032.9.34zm-3.432.403a.06.06 0 00-.052.03L6.254 6.788a.157.157 0 01-.135.078H3.253c-.056 0-.07.025-.041.074l5.81 10.156c.025.042.013.062-.034.063l-2.795.015a.218.218 0 00-.2.116l-1.32 2.31c-.044.078-.021.118.068.118l5.716.008c.046 0 .08.02.104.061l1.403 2.454c.046.081.092.082.139 0l5.006-8.76.783-1.382a.055.055 0 01.096 0l1.424 2.53a.122.122 0 00.107.062l2.763-.02a.04.04 0 00.035-.02.041.041 0 000-.04l-2.9-5.086a.108.108 0 010-.113l.293-.507 1.12-1.977c.024-.041.012-.062-.035-.062H9.2c-.059 0-.073-.026-.043-.077l1.434-2.505a.107.107 0 000-.114L9.225 1.774a.06.06 0 00-.053-.031zm6.29 8.02c.046 0 .058.02.034.06l-.832 1.465-2.613 4.585a.056.056 0 01-.05.029.058.058 0 01-.05-.029L8.498 9.841c-.02-.034-.01-.052.028-.054l.216-.012 6.722-.012z" fill="url(#lobe-icons-qwen-_R_0_)" fill-rule="nonzero"></path><defs><linearGradient id="lobe-icons-qwen-_R_0_" x1="0%" x2="100%" y1="0%" y2="0%"><stop offset="0%" stop-color="#6336E7" stop-opacity=".84"></stop><stop offset="100%" stop-color="#6F69F7" stop-opacity=".84"></stop></linearGradient></defs></symbol>
    <symbol id="logo-Zhipu" viewBox="0 0 24 24"><title>Zhipu</title><path d="M11.991 23.503a.24.24 0 00-.244.248.24.24 0 00.244.249.24.24 0 00.245-.249.24.24 0 00-.22-.247l-.025-.001zM9.671 5.365a1.697 1.697 0 011.099 2.132l-.071.172-.016.04-.018.054c-.07.16-.104.32-.104.498-.035.71.47 1.279 1.186 1.314h.366c1.309.053 2.338 1.173 2.286 2.523-.052 1.332-1.152 2.38-2.478 2.327h-.174c-.715.018-1.274.64-1.239 1.368 0 .124.018.23.053.337.209.373.54.658.96.8.75.23 1.517-.125 1.9-.782l.018-.035c.402-.64 1.17-.96 1.92-.711.854.284 1.378 1.226 1.099 2.167a1.661 1.661 0 01-2.077 1.102 1.711 1.711 0 01-.907-.711l-.017-.035c-.2-.323-.463-.58-.851-.711l-.056-.018a1.646 1.646 0 00-1.954.746 1.66 1.66 0 01-1.065.764 1.677 1.677 0 01-1.989-1.279c-.209-.906.332-1.83 1.257-2.043a1.51 1.51 0 01.296-.035h.018c.68-.071 1.151-.622 1.116-1.333a1.307 1.307 0 00-.227-.693 2.515 2.515 0 01-.366-1.403 2.39 2.39 0 01.366-1.208c.14-.195.21-.444.227-.693.018-.71-.506-1.261-1.186-1.332l-.07-.018a1.43 1.43 0 01-.299-.07l-.05-.019a1.7 1.7 0 01-1.047-2.114 1.68 1.68 0 012.094-1.101zm-5.575 10.11c.26-.264.639-.367.994-.27.355.096.633.379.728.74.095.362-.007.748-.267 1.013-.402.41-1.053.41-1.455 0a1.062 1.062 0 010-1.482zm14.845-.294c.359-.09.738.024.992.297.254.274.344.665.237 1.025-.107.36-.396.634-.756.718-.551.128-1.1-.22-1.23-.781a1.05 1.05 0 01.757-1.26zm-.064-4.39c.314.32.49.753.49 1.206 0 .452-.176.886-.49 1.206-.315.32-.74.5-1.185.5-.444 0-.87-.18-1.184-.5a1.727 1.727 0 010-2.412 1.654 1.654 0 012.369 0zm-11.243.163c.364.484.447 1.128.218 1.691a1.665 1.665 0 01-2.188.923c-.855-.36-1.26-1.358-.907-2.228a1.68 1.68 0 011.33-1.038c.593-.08 1.183.169 1.547.652zm11.545-4.221c.368 0 .708.2.892.524.184.324.184.724 0 1.048a1.026 1.026 0 01-.892.524c-.568 0-1.03-.47-1.03-1.048 0-.579.462-1.048 1.03-1.048zm-14.358 0c.368 0 .707.2.891.524.184.324.184.724 0 1.048a1.026 1.026 0 01-.891.524c-.569 0-1.03-.47-1.03-1.048 0-.579.461-1.048 1.03-1.048zm10.031-1.475c.925 0 1.675.764 1.675 1.706s-.75 1.705-1.675 1.705-1.674-.763-1.674-1.705c0-.942.75-1.706 1.674-1.706zm-2.626-.684c.362-.082.653-.356.761-.718a1.062 1.062 0 00-.238-1.028 1.017 1.017 0 00-.996-.294c-.547.14-.881.7-.752 1.257.13.558.675.907 1.225.783zm0 16.876c.359-.087.644-.36.75-.72a1.062 1.062 0 00-.237-1.019 1.018 1.018 0 00-.985-.301 1.037 1.037 0 00-.762.717c-.108.361-.017.754.239 1.028.245.263.606.377.953.305l.043-.01zM17.19 3.5a.631.631 0 00.628-.64c0-.355-.279-.64-.628-.64a.631.631 0 00-.628.64c0 .355.28.64.628.64zm-10.38 0a.631.631 0 00.628-.64c0-.355-.28-.64-.628-.64a.631.631 0 00-.628.64c0 .355.279.64.628.64zm-5.182 7.852a.631.631 0 00-.628.64c0 .354.28.639.628.639a.63.63 0 00.627-.606l.001-.034a.62.62 0 00-.628-.64zm5.182 9.13a.631.631 0 00-.628.64c0 .355.279.64.628.64a.631.631 0 00.628-.64c0-.355-.28-.64-.628-.64zm10.38.018a.631.631 0 00-.628.64c0 .355.28.64.628.64a.631.631 0 00.628-.64c0-.355-.279-.64-.628-.64zm5.182-9.148a.631.631 0 00-.628.64c0 .354.279.639.628.639a.631.631 0 00.628-.64c0-.355-.28-.64-.628-.64zm-.384-4.992a.24.24 0 00.244-.249.24.24 0 00-.244-.249.24.24 0 00-.244.249c0 .142.122.249.244.249zM11.991.497a.24.24 0 00.245-.248A.24.24 0 0011.99 0a.24.24 0 00-.244.249c0 .133.108.236.223.247l.021.001zM2.011 6.36a.24.24 0 00.245-.249.24.24 0 00-.244-.249.24.24 0 00-.244.249.24.24 0 00.244.249zm0 11.263a.24.24 0 00-.243.248.24.24 0 00.244.249.24.24 0 00.244-.249.252.252 0 00-.244-.248zm19.995-.018a.24.24 0 00-.245.248.24.24 0 00.245.25.24.24 0 00.244-.25.252.252 0 00-.244-.248z" fill="#3859FF" fill-rule="nonzero"></path></symbol>
    <symbol id="logo-ByteDance" viewBox="0 0 24 24"><title>ByteDance</title><path d="M14.944 18.587l-1.704-.445V10.01l1.824-.462c1-.254 1.84-.461 1.88-.453.032 0 .056 2.235.056 4.972v4.973l-.176-.008c-.104 0-.952-.207-1.88-.446z" fill="#00C8D2" fill-rule="nonzero"></path><path d="M7 16.542c0-2.736.024-4.98.064-4.98.032-.008.872.2 1.88.454l1.816.461-.016 4.05-.024 4.049-1.632.422c-.896.23-1.736.445-1.856.469L7 21.523v-4.98z" fill="#3C8CFF" fill-rule="nonzero"></path><path d="M19.24 12.477c0-9.03.008-9.515.144-9.475.072.024.784.207 1.576.406.792.207 1.576.405 1.744.445l.296.08-.016 8.56-.024 8.568-1.624.414c-.888.23-1.728.437-1.856.47l-.24.055v-9.523z" fill="#78E6DC" fill-rule="nonzero"></path><path d="M1 12.509c0-4.678.024-8.505.064-8.505.032 0 .872.207 1.872.454l1.824.461v7.582c0 4.16-.016 7.574-.032 7.574-.024 0-.872.215-1.88.47L1 21.013v-8.505z" fill="#325AB4"></path></symbol>
    <symbol id="logo-OpenAI" fill-rule="evenodd" viewBox="0 0 24 24"><title>OpenAI</title><path d="M9.205 8.658v-2.26c0-.19.072-.333.238-.428l4.543-2.616c.619-.357 1.356-.523 2.117-.523 2.854 0 4.662 2.212 4.662 4.566 0 .167 0 .357-.024.547l-4.71-2.759a.797.797 0 00-.856 0l-5.97 3.473zm10.609 8.8V12.06c0-.333-.143-.57-.429-.737l-5.97-3.473 1.95-1.118a.433.433 0 01.476 0l4.543 2.617c1.309.76 2.189 2.378 2.189 3.948 0 1.808-1.07 3.473-2.76 4.163zM7.802 12.703l-1.95-1.142c-.167-.095-.239-.238-.239-.428V5.899c0-2.545 1.95-4.472 4.591-4.472 1 0 1.927.333 2.712.928L8.23 5.067c-.285.166-.428.404-.428.737v6.898zM12 15.128l-2.795-1.57v-3.33L12 8.658l2.795 1.57v3.33L12 15.128zm1.796 7.23c-1 0-1.927-.332-2.712-.927l4.686-2.712c.285-.166.428-.404.428-.737v-6.898l1.974 1.142c.167.095.238.238.238.428v5.233c0 2.545-1.974 4.472-4.614 4.472zm-5.637-5.303l-4.544-2.617c-1.308-.761-2.188-2.378-2.188-3.948A4.482 4.482 0 014.21 6.327v5.423c0 .333.143.571.428.738l5.947 3.449-1.95 1.118a.432.432 0 01-.476 0zm-.262 3.9c-2.688 0-4.662-2.021-4.662-4.519 0-.19.024-.38.047-.57l4.686 2.71c.286.167.571.167.856 0l5.97-3.448v2.26c0 .19-.07.333-.237.428l-4.543 2.616c-.619.357-1.356.523-2.117.523zm5.899 2.83a5.947 5.947 0 005.827-4.756C22.287 18.339 24 15.84 24 13.296c0-1.665-.713-3.282-1.998-4.448.119-.5.19-.999.19-1.498 0-3.401-2.759-5.947-5.946-5.947-.642 0-1.26.095-1.88.31A5.962 5.962 0 0010.205 0a5.947 5.947 0 00-5.827 4.757C1.713 5.447 0 7.945 0 10.49c0 1.666.713 3.283 1.998 4.448-.119.5-.19 1-.19 1.499 0 3.401 2.759 5.946 5.946 5.946.642 0 1.26-.095 1.88-.309a5.96 5.96 0 004.162 1.713z"></path></symbol>
    <symbol id="logo-Kimi" viewBox="0 0 24 24"><title>Kimi</title><path d="M21.846 0a1.923 1.923 0 110 3.846H20.15a.226.226 0 01-.227-.226V1.923C19.923.861 20.784 0 21.846 0z" fill="#1783FF"></path><path d="M11.065 11.199l7.257-7.2c.137-.136.06-.41-.116-.41H14.3a.164.164 0 00-.117.051l-7.82 7.756c-.122.12-.302.013-.302-.179V3.82c0-.127-.083-.23-.185-.23H3.186c-.103 0-.186.103-.186.23V19.77c0 .128.083.23.186.23h2.69c.103 0 .186-.102.186-.23v-3.25c0-.069.025-.135.069-.178l2.424-2.406a.158.158 0 01.205-.023l6.484 4.772a7.677 7.677 0 003.453 1.283c.108.012.2-.095.2-.23v-3.06c0-.117-.07-.212-.164-.227a5.028 5.028 0 01-2.027-.807l-5.613-4.064c-.117-.078-.132-.279-.028-.381z" fill="#fff"></path></symbol>
    <symbol id="logo-Minimax" viewBox="0 0 24 24"><title>Minimax</title><defs><linearGradient id="lobe-icons-minimax-_R_0_" x1="0%" x2="100.182%" y1="50.057%" y2="50.057%"><stop offset="0%" stop-color="#E2167E"></stop><stop offset="100%" stop-color="#FE603C"></stop></linearGradient></defs><path d="M16.278 2c1.156 0 2.093.927 2.093 2.07v12.501a.74.74 0 00.744.709.74.74 0 00.743-.709V9.099a2.06 2.06 0 012.071-2.049A2.06 2.06 0 0124 9.1v6.561a.649.649 0 01-.652.645.649.649 0 01-.653-.645V9.1a.762.762 0 00-.766-.758.762.762 0 00-.766.758v7.472a2.037 2.037 0 01-2.048 2.026 2.037 2.037 0 01-2.048-2.026v-12.5a.785.785 0 00-.788-.753.785.785 0 00-.789.752l-.001 15.904A2.037 2.037 0 0113.441 22a2.037 2.037 0 01-2.048-2.026V18.04c0-.356.292-.645.652-.645.36 0 .652.289.652.645v1.934c0 .263.142.506.372.638.23.131.514.131.744 0a.734.734 0 00.372-.638V4.07c0-1.143.937-2.07 2.093-2.07zm-5.674 0c1.156 0 2.093.927 2.093 2.07v11.523a.648.648 0 01-.652.645.648.648 0 01-.652-.645V4.07a.785.785 0 00-.789-.78.785.785 0 00-.789.78v14.013a2.06 2.06 0 01-2.07 2.048 2.06 2.06 0 01-2.071-2.048V9.1a.762.762 0 00-.766-.758.762.762 0 00-.766.758v3.8a2.06 2.06 0 01-2.071 2.049A2.06 2.06 0 010 12.9v-1.378c0-.357.292-.646.652-.646.36 0 .653.29.653.646V12.9c0 .418.343.757.766.757s.766-.339.766-.757V9.099a2.06 2.06 0 012.07-2.048 2.06 2.06 0 012.071 2.048v8.984c0 .419.343.758.767.758.423 0 .766-.339.766-.758V4.07c0-1.143.937-2.07 2.093-2.07z" fill="url(#lobe-icons-minimax-_R_0_)" fill-rule="nonzero"></path></symbol>
    <symbol id="logo-Claude" viewBox="0 0 24 24"><title>Claude</title><path d="M4.709 15.955l4.72-2.647.08-.23-.08-.128H9.2l-.79-.048-2.698-.073-2.339-.097-2.266-.122-.571-.121L0 11.784l.055-.352.48-.321.686.06 1.52.103 2.278.158 1.652.097 2.449.255h.389l.055-.157-.134-.098-.103-.097-2.358-1.596-2.552-1.688-1.336-.972-.724-.491-.364-.462-.158-1.008.656-.722.881.06.225.061.893.686 1.908 1.476 2.491 1.833.365.304.145-.103.019-.073-.164-.274-1.355-2.446-1.446-2.49-.644-1.032-.17-.619a2.97 2.97 0 01-.104-.729L6.283.134 6.696 0l.996.134.42.364.62 1.414 1.002 2.229 1.555 3.03.456.898.243.832.091.255h.158V9.01l.128-1.706.237-2.095.23-2.695.08-.76.376-.91.747-.492.584.28.48.685-.067.444-.286 1.851-.559 2.903-.364 1.942h.212l.243-.242.985-1.306 1.652-2.064.73-.82.85-.904.547-.431h1.033l.76 1.129-.34 1.166-1.064 1.347-.881 1.142-1.264 1.7-.79 1.36.073.11.188-.02 2.856-.606 1.543-.28 1.841-.315.833.388.091.395-.328.807-1.969.486-2.309.462-3.439.813-.042.03.049.061 1.549.146.662.036h1.622l3.02.225.79.522.474.638-.079.485-1.215.62-1.64-.389-3.829-.91-1.312-.329h-.182v.11l1.093 1.068 2.006 1.81 2.509 2.33.127.578-.322.455-.34-.049-2.205-1.657-.851-.747-1.926-1.62h-.128v.17l.444.649 2.345 3.521.122 1.08-.17.353-.608.213-.668-.122-1.374-1.925-1.415-2.167-1.143-1.943-.14.08-.674 7.254-.316.37-.729.28-.607-.461-.322-.747.322-1.476.389-1.924.315-1.53.286-1.9.17-.632-.012-.042-.14.018-1.434 1.967-2.18 2.945-1.726 1.845-.414.164-.717-.37.067-.662.401-.589 2.388-3.036 1.44-1.882.93-1.086-.006-.158h-.055L4.132 18.56l-1.13.146-.487-.456.061-.746.231-.243 1.908-1.312-.006.006z" fill="#D97757" fill-rule="nonzero"></path></symbol>
    <symbol id="logo-Gemini" viewBox="0 0 24 24"><title>Gemini</title><path d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z" fill="#3186FF"></path><path d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z" fill="url(#lobe-icons-gemini-0-_R_0_)"></path><path d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z" fill="url(#lobe-icons-gemini-1-_R_0_)"></path><path d="M20.616 10.835a14.147 14.147 0 01-4.45-3.001 14.111 14.111 0 01-3.678-6.452.503.503 0 00-.975 0 14.134 14.134 0 01-3.679 6.452 14.155 14.155 0 01-4.45 3.001c-.65.28-1.318.505-2.002.678a.502.502 0 000 .975c.684.172 1.35.397 2.002.677a14.147 14.147 0 014.45 3.001 14.112 14.112 0 013.679 6.453.502.502 0 00.975 0c.172-.685.397-1.351.677-2.003a14.145 14.145 0 013.001-4.45 14.113 14.113 0 016.453-3.678.503.503 0 000-.975 13.245 13.245 0 01-2.003-.678z" fill="url(#lobe-icons-gemini-2-_R_0_)"></path><defs><linearGradient gradientUnits="userSpaceOnUse" id="lobe-icons-gemini-0-_R_0_" x1="7" x2="11" y1="15.5" y2="12"><stop stop-color="#08B962"></stop><stop offset="1" stop-color="#08B962" stop-opacity="0"></stop></linearGradient><linearGradient gradientUnits="userSpaceOnUse" id="lobe-icons-gemini-1-_R_0_" x1="8" x2="11.5" y1="5.5" y2="11"><stop stop-color="#F94543"></stop><stop offset="1" stop-color="#F94543" stop-opacity="0"></stop></linearGradient><linearGradient gradientUnits="userSpaceOnUse" id="lobe-icons-gemini-2-_R_0_" x1="3.5" x2="17.5" y1="13.5" y2="12"><stop stop-color="#FABC12"></stop><stop offset=".46" stop-color="#FABC12" stop-opacity="0"></stop></linearGradient></defs></symbol>
`,
);

// All edits are in-memory and last only for the current console session.
window.createModelDirectory = function ({
  icon,
  escapeHTML: esc,
  pageHeading,
  panel,
  tabs,
  openDialog,
  channelDetail,
  statusBadge,
  table,
  filterText,
  selectFilter,
  matchesText,
  actionButton,
  openDrawer,
  closeDrawer,
  detailList,
  toast,
  state,
  render,
  navigate,
}) {
  const brands = [
    ["DeepSeek", "DeepSeek", "国内", /^deepseek/i],
    ["OpenAI", "OpenAI", "海外", /^(gpt-|o[134]\b|text-embedding-3|dall-e)/i],
    ["Claude", "Anthropic", "海外", /^claude-/i],
    ["Gemini", "Google", "海外", /^(gemini|imagen|veo)-/i],
    ["Qwen", "阿里巴巴", "国内", /^(qwen|wan-|text-embedding-v4)/i],
    ["Zhipu", "智谱", "国内", /^(chat)?glm-/i],
    ["Kimi", "月之暗面", "国内", /^(kimi|moonshot)-/i],
    ["Minimax", "MiniMax", "国内", /^minimax-/i],
    ["ByteDance", "字节跳动", "国内", /^(doubao|seedance|seedream)-/i],
  ].map(([key, name, region, pattern]) => ({ key, name, region, pattern }));
  const unknown = { key: "unknown", name: "未识别", region: "未分类" };
  // Simulated channel configuration. A mapping changes the upstream ID only.
  const bindings = {
    101: [
      "gpt-6.2-sol",
      "gpt-image-2",
      "gpt-6.2-astra",
      { id: "unified-chat", upstream: "gpt-6.2-sol" },
    ],
    102: ["gpt-6.2-sol", "gpt-6.2-astra"],
    103: ["claude-sonnet-5-5", "claude-opus-5-5"],
    104: ["gemini-4-neon", "gemini-4-carbon", { id: "gemini-4-hydrogen", enabled: false }],
    105: [
      "DeepSeek-V4-Pro-0813",
      "DeepSeek-V4.1-Flash",
      { id: "unified-chat", upstream: "DeepSeek-V4-Pro-0813" },
    ],
    106: [
      "DeepSeek-V4-Pro-0813",
      "qwen4-max",
      "kimi-k3.1-pro",
      { id: "glm-5.3", enabled: false },
      "DeepSeek-V4.1-Flash",
      "glm-5.3-flash",
      "qwen3.8-2.4t-a95b",
      "qwen-image-plus",
      "text-embedding-v4",
    ],
    107: ["doubao-seedance-2-5-260628"],
    108: [
      "DeepSeek-V4-Pro-0813",
      "gpt-6.2-sol",
      { id: "claude-sonnet-5-5", enabled: false },
      "qwen4-max",
      "gemini-4-neon",
      "kimi-k3.1-pro",
      { id: "glm-5.3", enabled: false },
      "MiniMax-M3.1-Flash",
      "enterprise-assistant-v2",
      { id: "qwen3.8-2.4t-a95b", enabled: false },
    ],
    109: [{ id: "seedance-2.5-j", upstream: "doubao-seedance-2-5-260628" }],
    110: ["DeepSeek-V4.1-Flash", "glm-5.3-flash"],
    111: ["DeepSeek-V4.1-Flash"],
  };
  // Explicit sample assignments. Supplier identity is independent of endpoints and model brands.
  const suppliers = [
    [
      1,
      "京东云",
      "JD",
      "https://console.jd.example.com",
      "视频生成",
      [
        [11, "通用接口", "https://api.jd.example.com"],
        [12, "视频接口", "https://video.jd.example.com"],
        [13, "备用接口", "https://backup.jd.example.com"],
      ],
    ],
    [
      2,
      "火山引擎",
      "Volcengine",
      "",
      "视频生成",
      [
        [21, "方舟接口", "https://ark.example.com/api/v3"],
        [22, "备用接口", "https://backup.ark.example.com/api/v3"],
      ],
    ],
    [3, "阿里云百炼", "Bailian", "", "", [[31, "兼容接口", "https://dashscope.aliyuncs.com"]]],
    [4, "DeepSeek", "", "", "", [[41, "官方接口", "https://api.deepseek.com"]]],
    [5, "OpenAI", "", "", "", [[51, "官方接口", "https://api.openai.com"]]],
    [
      6,
      "Microsoft Azure",
      "Azure",
      "",
      "日本东部",
      [[61, "日本东部", "https://example.openai.azure.com"]],
    ],
    [7, "Anthropic", "", "", "", [[71, "官方接口", "https://api.anthropic.com"]]],
    [
      8,
      "Google AI",
      "Google",
      "",
      "",
      [[81, "通用接口", "https://generativelanguage.googleapis.com"]],
    ],
    [9, "企业推理", "", "", "", [[91, "通用接口", "https://backup.example.com"]]],
  ].map(([id, name, alias, consoleUrl, note, addresses]) => ({
    id,
    name,
    alias,
    consoleUrl,
    note,
    addresses: addresses.map(([id, label, url]) => ({ id, label, url })),
  }));
  let nextSupplierId = 10;
  let nextAddressId = 100;
  // Each channel references a stable supplier and one address within that supplier.
  const assignments = {
    101: [5, 51],
    102: [6, 61],
    103: [7, 71],
    104: [8, 81],
    105: [4, 41],
    106: [3, 31],
    107: [2, 21],
    108: [9, 91],
    109: [1, 12],
    110: [1, 11],
    111: [1, 13],
  };
  const channels = [
    ...window.prototypeData.channels,
    ...[
      [107, "火山引擎 · 主账户", 10],
      [108, "企业推理 · 备用", 30],
      [109, "京东云 · JD", 10],
      [110, "京东云 · 主账户", 10],
      [111, "京东云 · 备用账户", 30],
    ].map(([id, name, priority]) => ({
      id,
      name,
      priority,
      type: "OpenAI 兼容",
      weight: 100,
      success: 99.92,
      latency: 608,
      region: "中国",
      status: "active",
      lastTest: "2026-12-09 10:22",
    })),
  ].map((channel) => {
    const [supplierId, addressId] = assignments[channel.id] ?? [0, 0];
    return {
      ...channel,
      supplierId,
      addressId,
      models: bindings[channel.id]?.length ?? channel.models,
    };
  });
  const supplierFor = (channel) => suppliers.find((s) => s.id === channel.supplierId);
  const addressFor = (channel) =>
    supplierFor(channel)?.addresses.find((a) => a.id === channel.addressId);
  const metadata = new Map(
    [
      [
        "DeepSeek-V4-Pro-0813",
        "DeepSeek V4 Pro",
        "文本",
        "推理 编程 工具调用",
        "适用于复杂推理、代码生成和工具调用。",
      ],
      ["gpt-6.2-sol", "GPT-6.2 Sol", "多模态", "视觉 推理 编程", "支持图文分析、编程和复杂推理。"],
      [
        "doubao-seedance-2-5-260628",
        "Seedance 2.5",
        "视频",
        "文生视频 图生视频",
        "根据文字或参考图生成视频。",
      ],
      [
        "seedance-2.5-j",
        "Seedance 2.5 J",
        "视频",
        "文生视频 图生视频",
        "根据文字或参考图生成视频。",
      ],
      [
        "claude-sonnet-5-5",
        "Claude Sonnet 5.5",
        "多模态",
        "编程 视觉 工具调用",
        "适合代码审查和长文档分析。",
      ],
      ["qwen4-max", "Qwen4 Max", "多模态", "视觉 推理 工具调用", "支持多模态问答和中文文档处理。"],
      ["gemini-4-neon", "Gemini 4 Neon", "多模态", "视觉 推理", "支持图文理解和推理。"],
      [
        "kimi-k3.1-pro",
        "Kimi K3.1 Pro",
        "多模态",
        "视觉 编程 推理",
        "支持长文本阅读与代码分析。",
        true,
      ],
      ["glm-5.3", "GLM-5.3", "文本", "推理 编程", "适合中文推理和编程。"],
      ["MiniMax-M3.1-Flash", "MiniMax M3.1 Flash", "文本", "编程 工具调用", "适合低延迟文本任务。"],
      [
        "enterprise-assistant-v2",
        "Enterprise Assistant",
        "文本",
        "企业问答",
        "企业知识库问答模型。",
      ],
      ["gpt-image-2", "GPT Image 2", "图像", "文生图", "根据提示词生成图像。"],
      ["DeepSeek-V4.1-Flash", "DeepSeek V4.1 Flash", "文本", "推理 工具调用", "适合交互式对话。"],
      ["gpt-6.2-astra", "GPT-6.2 Astra", "多模态", "视觉 编程", "支持图文分析和代码生成。"],
      ["claude-opus-5-5", "Claude Opus 5.5", "多模态", "视觉 编程 推理", "适合多步骤推理和编程。"],
      ["gemini-4-carbon", "Gemini 4 Carbon", "多模态", "视觉 编程", "支持图像理解与编程。", true],
      ["glm-5.3-flash", "GLM-5.3 Flash", "文本", "推理 编程", "适合实时对话。"],
      ["qwen3.8-2.4t-a95b", "Qwen3.8", "文本", "编程 推理", "适合复杂文本分析。"],
      ["gemini-4-hydrogen", "Gemini 4 Hydrogen", "多模态", "视觉 推理", "支持图文推理。"],
      ["qwen-image-plus", "Qwen Image Plus", "图像", "文生图", "适合海报与插画创作。"],
      ["text-embedding-v4", "Text Embedding V4", "向量", "语义检索", "将文本转换为向量。"],
      ["unified-chat", "Unified Chat", "文本", "企业问答", "企业对话入口。"],
    ].map(([id, name, type, tags, description, hidden = false], order) => [
      id,
      { name, type, tags, description, hidden, order },
    ]),
  );
  const routesById = new Map();
  for (const channel of channels) {
    for (const entry of bindings[channel.id] || []) {
      const {
        id,
        upstream = id,
        enabled = true,
      } = typeof entry === "string" ? { id: entry } : entry;
      if (!routesById.has(id)) routesById.set(id, []);
      routesById.get(id).push({ channel, upstream, enabled });
    }
  }
  function matchProvider(id) {
    const normalized = id
      .split("/")
      .pop()
      .trim()
      .replace(/[\s_]+/g, "-");
    return brands.find((b) => b.pattern.test(normalized));
  }
  function identifyProvider(id, routes) {
    const candidates = new Set();
    let mapped = false;
    for (const { upstream } of routes) {
      const match = matchProvider(upstream);
      if (!match) continue;
      candidates.add(match);
      if (upstream !== id) mapped = true;
    }
    if (candidates.size > 1) return { auto: unknown, source: "渠道映射冲突" };
    const [auto = matchProvider(id)] = candidates;
    if (!auto) return { auto: unknown, source: "未匹配到厂商" };
    return { auto, source: mapped ? "根据上游映射识别" : "根据模型 ID 识别" };
  }
  const models = Array.from(routesById, ([id, routes], i) => {
    const info = metadata.get(id) || {
      name: id,
      type: "未分类",
      tags: "",
      description: "",
      hidden: false,
      order: metadata.size,
    };
    const targets = new Set(routes.map((r) => r.upstream));
    const [target] = targets;
    return {
      id,
      ...info,
      routes,
      ...identifyProvider(id, routes),
      base: targets.size > 1 ? "各渠道不同" : metadata.get(target)?.name || target,
      available: routes.filter((r) => r.enabled).length,
      requests: 10000 - i * 223 + (i % 3) * 710,
      tokens: ["视频", "图像"].includes(info.type) ? 0 : 5000000 - i * 92100 + (i % 4) * 107000,
    };
  }).sort((a, b) => a.order - b.order);
  let policy = { domestic: true, discounted: true, regions: {} };
  let manualOrder = models.slice();
  let sort = "manual";
  let page = 1;
  const size = 10;
  const drawer = document.getElementById("drawer");
  const brand = (m) => brands.find((b) => b.key === m.override) || m.auto;
  const region = (m, config = policy) => config.regions[brand(m).key] || brand(m).region;
  const listed = (m) => !m.hidden && m.available > 0;
  const visible = (m, config = policy) =>
    listed(m) && (!config.domestic || region(m, config) === "国内");
  const count = (test, rows = models) => rows.filter(test).length;
  const button = (label, action, options) => actionButton(label, "directory-" + action, options);
  const close = '<button class="btn" type="button" data-action="close-drawer">取消</button>';
  const filterKeys = ["md-query", "md-supplier", "md-brand", "md-region", "md-display", "md-route"];
  const options = (all, values) =>
    [all, ...values].map((label, i) => ({ value: i ? label : "all", label }));
  const byDisplay = {
    访客可见: (m) => visible(m),
    访客不可见: (m) => !visible(m),
    目录隐藏: (m) => m.hidden,
    地区限制: (m) => reason(m) === "地区限制",
    地区未确定: (m) => reason(m) === "地区未确定",
  };
  const byRoute = {
    全部可用: (m) => m.available === m.routes.length,
    部分可用: (m) => m.available > 0 && m.available < m.routes.length,
    无可用渠道: (m) => !m.available,
  };
  function reason(m, config = policy) {
    if (m.hidden) return "目录隐藏";
    if (!m.available) return "无可用渠道";
    if (visible(m, config)) return "可见";
    return region(m, config) === "未分类" ? "地区未确定" : "地区限制";
  }
  function logo(b) {
    if (b === unknown) return icon("box", "icon md-logo");
    return `<svg class="md-logo md-${b.key}" aria-hidden="true"><use href="#logo-${b.key}"></use></svg>`;
  }
  function identity(m) {
    return `<span class="md-identity">${logo(brand(m))}<span><strong>${esc(m.name)}</strong><code>${esc(m.id)}</code></span></span>`;
  }
  const supplierName = (channel) => supplierFor(channel)?.name ?? "未指定";
  const supplierOptions = () => [
    ...suppliers.map((s) => ({ value: String(s.id), label: s.name })),
    { value: "0", label: "未指定" },
  ];
  const suppliedBy = (m, id) => m.routes.some((r) => r.channel.supplierId === id);
  const supplierTab = () => location.hash === "#/models?tab=suppliers";
  function header(actions) {
    const description = supplierTab()
      ? "在这里统一维护 API 地址，渠道按供应商选择地址。"
      : "按对外模型 ID 汇总渠道，模型厂商和地区自动识别。";
    return (
      pageHeading("模型与供应商", description, actions) +
      tabs(
        [
          { id: "catalog", label: "模型目录" },
          { id: "suppliers", label: "供应商" },
        ],
        supplierTab() ? "suppliers" : "catalog",
        "directory-tab",
      )
    );
  }
  function relatedCell(id, action, label, values) {
    const text = values.join("、");
    return `<td><span class="md-mobile-label">${label}</span>${text ? `<button type="button" class="md-plain md-cell-list" data-action="directory-${action}" data-id="${id}" aria-haspopup="dialog"><span class="sr-only">${label}</span>${esc(text)}</button>` : '<span class="md-muted">—</span>'}</td>`;
  }
  function supplierTable() {
    const rows = [];
    for (const s of suppliers) {
      const linked = channels.filter((c) => c.supplierId === s.id);
      const covered = models.filter((m) => suppliedBy(m, s.id));
      if (
        !matchesText(
          [
            s.name,
            s.alias,
            s.note,
            s.consoleUrl,
            ...s.addresses.flatMap((a) => [a.url, a.label]),
            ...linked.map((c) => c.name),
            ...covered.flatMap((m) => [m.name, m.id]),
          ],
          "supplier-query",
        )
      )
        continue;
      rows.push(`<tr>
        <td><strong>${esc(s.name)}</strong>${s.alias ? `<span class="cell-secondary">${esc(s.alias)}</span>` : ""}</td>
        ${relatedCell(
          s.id,
          "supplier-addresses",
          "API 地址",
          s.addresses.map((a) => a.url),
        )}
        ${relatedCell(
          s.id,
          "supplier-channels",
          "关联渠道",
          linked.map((c) => c.name),
        )}
        ${relatedCell(
          s.id,
          "supplier-models",
          "覆盖模型",
          covered.map((m) => m.name),
        )}
        <td><button class="table-link" data-action="directory-supplier-edit" data-id="${s.id}">编辑</button></td>
      </tr>`);
    }
    return table(["供应商", "API 地址", "关联渠道", "覆盖模型", "操作"], rows, {
      label: "供应商列表",
    });
  }
  const channelModels = (channel) =>
    models.filter((m) => m.routes.some((r) => r.channel === channel));
  function relatedItems(owner, kind) {
    const supplier = kind === "channel-models" ? null : owner;
    const items = [];
    if (kind === "addresses") {
      for (const address of supplier.addresses) {
        const usage = channels.filter(
          (c) => c.supplierId === supplier.id && c.addressId === address.id,
        );
        items.push(
          `<button type="button" class="md-item" data-action="directory-supplier-edit" data-id="${supplier.id}" data-value="${address.id}"><span><strong>${esc(address.label)}</strong><code>${esc(address.url)}</code><small>${esc(usage.map((c) => c.name).join("、")) || "未关联"}</small></span>${icon("edit")}</button>`,
        );
      }
    } else if (kind === "channels") {
      for (const c of channels.filter((c) => c.supplierId === supplier.id)) {
        items.push(
          `<button type="button" class="md-item" data-action="directory-linked-channel" data-id="${c.id}"><span><strong>${esc(c.name)}</strong><small>${esc(addressFor(c)?.label)} · ${esc(addressFor(c)?.url)}</small></span>${statusBadge(c.status)}${icon("chevron-right")}</button>`,
        );
      }
    } else {
      for (const m of supplier
        ? models.filter((m) => suppliedBy(m, supplier.id))
        : channelModels(owner)) {
        items.push(
          `<button type="button" class="md-item" data-action="directory-linked-model" data-id="${esc(m.id)}">${identity(m)}${icon("chevron-right")}</button>`,
        );
      }
    }
    const title = {
      addresses: "API 地址",
      channels: "关联渠道",
      models: "覆盖模型",
      "channel-models": "关联模型",
    }[kind];
    openDialog(title, `<div class="md-items">${items.join("")}</div>`, {
      formId: "md-collection",
      description: `${owner.name} · ${items.length}`,
      footer: `<button class="btn" value="cancel">关闭</button>${kind === "addresses" ? button("编辑供应商", "supplier-edit", { id: supplier.id, primary: true }) : ""}`,
    });
    bindDirectoryDialog("md-collection");
  }
  function supplierView() {
    const unassigned = channels.filter((c) => !c.supplierId).length;
    const filters = `<div class="filter-bar md-supplier-filters">
      ${filterText("supplier-query", "搜索供应商、地址、渠道或模型", "搜索供应商")}
      ${unassigned ? `<button class="md-plain md-inline" data-action="directory-unassigned" data-id="0">${icon("info", "icon icon-sm")}<span>未指定供应商的渠道</span><b>${unassigned}</b>${icon("chevron-right", "icon icon-sm")}</button>` : ""}
    </div>`;
    return `<div class="md-page md-suppliers">${header(button("新增供应商", "supplier-edit", { primary: true, icon: "plus" }))}
      ${panel("", filters + supplierTable(), { flush: true })}</div>`;
  }
  function bindDirectoryDialog(formId) {
    const form = document.getElementById(formId);
    // Enter saves the form. The header and footer cancel buttons bypass validation.
    for (const cancel of form.querySelectorAll('button[value="cancel"]')) {
      cancel.type = "button";
      cancel.onclick = () => form.closest("dialog").close();
    }
    return form;
  }
  function addressFields(address) {
    return `<div class="md-address-row" data-address="${address?.id ?? 0}">
      <input class="input" name="label" maxlength="36" aria-label="接口名称" required placeholder="如：通用接口" value="${esc(address?.label)}">
      <input class="input" name="url" type="url" required aria-label="API 地址" placeholder="https://api.example.com" value="${esc(address?.url)}">
      <button class="icon-button" type="button" aria-label="移除地址" title="移除地址">${icon("trash")}</button>
    </div>`;
  }
  function validateHttp(input) {
    let message = "";
    if (input.value) {
      try {
        const url = new URL(input.value);
        if (
          !["http:", "https:"].includes(url.protocol) ||
          url.username ||
          url.password ||
          url.hash ||
          url.search
        )
          message = "请填写不含凭据、查询参数或片段的 HTTP 或 HTTPS 地址";
      } catch {
        message = "请输入有效的 API 地址";
      }
    }
    input.setCustomValidity(localText(message));
  }
  function localText(text) {
    return document.documentElement.lang === "en" ? window.LightingCopy.translate(text) : text;
  }
  function supplierForm(supplier, remove = false, focusId) {
    const assigned = supplier ? channels.filter((c) => c.supplierId === supplier.id) : [];
    if (remove && (!supplier || assigned.length)) return;
    const body = remove
      ? `<p><span>确认删除供应商</span>「${esc(supplier.name)}」？</p>`
      : `<div class="md-form-stack">
      <div class="md-field-grid">
        <label class="field"><span>供应商名称</span><input class="input" name="name" maxlength="50" required autofocus placeholder="输入供应商名称" value="${esc(supplier?.name)}"></label>
        <label class="field"><span>简称</span><input class="input" name="alias" maxlength="30" placeholder="选填" value="${esc(supplier?.alias)}"></label>
      </div>
      <section class="md-address-editor">
        <div class="md-line"><h3>API 地址</h3><button class="table-link md-inline" type="button" id="md-add-address">${icon("plus", "icon icon-sm")}<span>添加地址</span></button></div>
        <div class="md-address-heading"><span>接口名称</span><span>接口 URL</span></div>
        <div id="md-addresses">${supplier ? supplier.addresses.map(addressFields).join("") : addressFields()}</div>
        <div id="md-impact-address" aria-live="polite"></div>
      </section>
      <label class="field"><span>管理后台</span><input type="url" class="input" name="consoleUrl" placeholder="https://console.example.com" value="${esc(supplier?.consoleUrl)}"></label>
      <label class="field"><span>备注</span><textarea class="textarea" name="note" maxlength="120" rows="2" placeholder="选填">${esc(supplier?.note)}</textarea></label>
    </div>`;
    openDialog(remove ? "删除供应商" : supplier ? "编辑供应商" : "新增供应商", body, {
      wide: !remove,
      formId: "md-supplier-form",
      footer: `${supplier && !assigned.length && !remove ? button("删除供应商", "supplier-remove", { id: supplier.id, danger: true }) : ""}
        <button class="btn" value="cancel">取消</button>
        <button class="btn ${remove ? "btn-danger" : "btn-primary"}" value="default">${remove ? "确认删除" : "保存"}</button>`,
    });
    const form = bindDirectoryDialog("md-supplier-form");
    const list = form.querySelector("#md-addresses");
    const impact = form.querySelector("#md-impact-address");
    const name = form.elements.namedItem("name");
    function validate(updateImpact = true) {
      const duplicate = suppliers.some(
        (s) => s !== supplier && s.name.toLowerCase() === name.value.trim().toLowerCase(),
      );
      name.setCustomValidity(
        localText(!name.value.trim() ? "请输入供应商名称" : duplicate ? "供应商名称已存在" : ""),
      );
      validateHttp(form.elements.consoleUrl);
      const urls = new Set();
      const changes = [];
      for (const row of list.children) {
        const label = row.querySelector('[name="label"]');
        const url = row.querySelector('[name="url"]');
        label.setCustomValidity(label.value.trim() ? "" : localText("请输入接口名称"));
        validateHttp(url);
        if (url.value && url.validity.valid) {
          const key = new URL(url.value).href.replace(/\/+$/, "");
          if (urls.has(key)) url.setCustomValidity(localText("该供应商已添加此地址"));
          urls.add(key);
        }
        const previous = supplier?.addresses.find((a) => a.id === Number(row.dataset.address));
        if (previous && previous.url !== url.value.trim()) {
          const linked = assigned.filter((c) => c.addressId === previous.id);
          if (linked.length)
            changes.push(
              `<li><strong>${esc(previous.label)}</strong> · ${esc(linked.map((c) => c.name).join("、"))}</li>`,
            );
        }
      }
      if (!updateImpact) return;
      impact.innerHTML = changes.length
        ? `<div class="md-address-alert"><strong>以下渠道将使用新地址</strong><ul>${changes.join("")}</ul>
        <label class="md-inline"><input type="checkbox" name="ack" required><span>确认更新以上渠道的 API 地址</span></label></div>`
        : "";
    }
    if (!remove) {
      form.oninput = (e) => {
        if (e.target.name !== "ack") validate(e.target.name === "url");
      };
      form.querySelector("#md-add-address").onclick = () => {
        list.insertAdjacentHTML("beforeend", addressFields());
        validate();
        list.lastElementChild.querySelector("input").focus();
      };
      list.onclick = (e) => {
        const row = e.target.closest("button")?.closest(".md-address-row");
        if (!row) return;
        const usage = assigned.filter((c) => c.addressId === Number(row.dataset.address));
        validate();
        if (usage.length || list.children.length === 1) {
          impact.insertAdjacentHTML(
            "afterbegin",
            `<div class="md-address-alert" role="alert">${usage.length ? `<strong>请先为以下渠道更换地址</strong><p>${esc(usage.map((c) => c.name).join("、"))}</p>` : "请至少保留一个 API 地址"}</div>`,
          );
          impact.scrollIntoView({ block: "nearest" });
          return;
        }
        row.remove();
        validate();
      };
      if (focusId) list.querySelector(`[data-address="${Number(focusId)}"] [name="url"]`)?.focus();
    }
    form.onsubmit = (e) => {
      e.preventDefault();
      e.stopPropagation();
      if (remove) {
        suppliers.splice(suppliers.indexOf(supplier), 1);
        for (const key of ["md-supplier", "channels-supplier"]) {
          if (state.filters[key] === String(supplier.id)) delete state.filters[key];
        }
      } else {
        const values = new FormData(form);
        const addresses = Array.from(list.children, (row) => ({
          id: Number(row.dataset.address) || nextAddressId++,
          label: row.querySelector('[name="label"]').value.trim(),
          url: row.querySelector('[name="url"]').value.trim(),
        }));
        const item = {
          name: name.value.trim(),
          alias: values.get("alias").trim(),
          consoleUrl: values.get("consoleUrl").trim(),
          note: values.get("note").trim(),
          addresses,
        };
        if (supplier) Object.assign(supplier, item);
        else suppliers.unshift({ id: nextSupplierId++, ...item });
      }
      delete state.filters["supplier-query"];
      form.closest("dialog").close();
      render();
      toast(remove ? "供应商已删除" : "供应商已保存");
    };
  }
  function channelsView() {
    const supplier = state.filters["channels-supplier"] || "all";
    const status = state.filters["channels-status"] || "all";
    const filtered = channels.filter((c) => {
      const address = addressFor(c);
      return (
        (supplier === "all" || String(c.supplierId) === supplier) &&
        (status === "all" || status === c.status) &&
        matchesText(
          [
            c.name,
            supplierName(c),
            supplierFor(c)?.alias ?? "",
            c.type,
            address?.label ?? "",
            address?.url ?? "",
          ],
          "channels-query",
        )
      );
    });
    const actions =
      actionButton("请求处理配置", "request-policies", { icon: "settings" }) +
      actionButton("新增渠道", "create-channel", { primary: true, icon: "plus" });
    const filters = `<div class="filter-bar md-channel-filters">
      ${filterText("channels-query", "搜索渠道、供应商或 API 地址", "搜索渠道")}
      ${selectFilter("channels-supplier", "供应商", [{ value: "all", label: "全部供应商" }, ...supplierOptions()])}
      ${selectFilter("channels-status", "渠道状态", [
        { value: "all", label: "全部状态" },
        { value: "active", label: "正常" },
        { value: "degraded", label: "性能波动" },
      ])}
      ${actionButton("测试全部", "test-all-channels", { small: true, icon: "zap" })}
    </div>`;
    const rows = filtered.map((c) => {
      const addr = addressFor(c);
      return `<tr><td><button class="md-plain md-channel-name" data-action="channel-detail" data-id="${c.id}">${esc(c.name)}</button><span class="cell-secondary">ID ${c.id}</span></td>
        <td><button class="md-plain md-channel-supplier" data-action="edit-channel" data-id="${c.id}"><span>${esc(supplierName(c))}</span><code>${esc(addr?.url ?? "—")}</code></button></td>
        <td><span>${esc(c.type)}</span><span class="cell-secondary">${esc(c.region)}</span></td>
        ${relatedCell(
          c.id,
          "channel-models",
          "关联模型",
          channelModels(c).map((m) => m.name),
        )}
        <td><span class="md-mobile-label">优先级 / 权重</span>${c.priority} / ${c.weight}</td>
        <td><span class="md-mobile-label">成功率 / 延迟</span>${c.success == null ? "—" : c.success.toFixed(2) + "%"}<span class="cell-secondary">${c.latency == null ? "—" : c.latency + " ms"}</span></td>
        <td>${statusBadge(c.status, c.status === "active" ? "正常" : "性能波动")}</td>
        <td><div class="row-actions"><button class="table-link" data-action="test-channel" data-id="${c.id}">测试</button>
          <button class="table-link" data-action="edit-channel" data-id="${c.id}">编辑</button></div></td>
      </tr>`;
    });
    const results = table(
      [
        "渠道",
        "供应商 / API 地址",
        "协议 / 区域",
        "关联模型",
        "优先级 / 权重",
        "成功率 / 延迟",
        "状态",
        "操作",
      ],
      rows,
      { label: "渠道列表" },
    );
    return `<div class="md-page md-channel-page">${pageHeading("渠道与请求策略", "选择供应商提供的 API 地址，管理渠道密钥、模型映射和调度策略。", actions)}
      <div class="alert alert-warning">${icon("alert")}<div><strong>2 个渠道需要关注</strong><p>Azure 日本东部延迟升高，Google AI 亚太出现限流。</p></div></div>
      ${panel("", filters + results, { flush: true, className: "md-channel-table" })}</div>`;
  }
  function channelForm(channel) {
    const supplierId = channel?.supplierId;
    const supplierField = `<label class="field"><span>供应商</span>
      <select required class="select lighting-select" data-size="sm" name="supplierId"><option value="">请选择供应商</option>
        ${suppliers.map((s) => `<option value="${s.id}" ${s.id === supplierId ? "selected" : ""}>${esc(s.name)}</option>`).join("")}</select></label>
      <label class="field"><span>API 地址</span><select class="select lighting-select" data-size="sm" name="addressId" required></select></label>`;
    const settings = channel
      ? `
      <div class="md-field-grid"><label class="field"><span>优先级</span><input class="input" name="priority" type="number" required value="${channel.priority}"></label>
      <label class="field"><span>权重</span><input class="input" name="weight" type="number" required value="${channel.weight}"></label></div>
      <label class="field"><span>模型映射</span><input class="input" name="mapping" value="${esc(
        channel.mapping ??
          (bindings[channel.id] || [])
            .filter((e) => e.upstream)
            .map((e) => e.id + " → " + e.upstream)
            .join(", "),
      )}" placeholder="对外模型 ID → 上游模型 ID"></label>`
      : `<label class="field"><span>协议类型</span><select class="select lighting-select" data-size="sm" name="type">${["OpenAI", "Azure", "Claude", "Gemini", "OpenAI 兼容"].map((type) => `<option value="${type}">${type}</option>`).join("")}</select></label>
       <label class="field"><span>渠道凭据</span><input class="input" type="password" autocomplete="off" placeholder="仅作演示，请勿填写真实密钥"></label>`;
    openDialog(
      channel ? "编辑渠道配置" : "新增渠道",
      `<div class="md-form-stack"><label class="field"><span>渠道名称</span><input class="input" name="name" value="${esc(channel?.name)}" maxlength="60" required ${channel ? "readonly" : ""}></label>${supplierField}${settings}</div>`,
      {
        formId: "md-channel-form",
        description: "API 地址由供应商统一维护，渠道只选择已有地址。",
        footer:
          '<button class="btn" value="cancel" formnovalidate>取消</button><button class="btn btn-primary" value="default">保存</button>',
      },
    );
    const form = bindDirectoryDialog("md-channel-form");
    const select = form.elements.addressId;
    function updateAddresses(currentId) {
      const supplier = suppliers.find((s) => s.id === Number(form.elements.supplierId.value));
      const addresses = supplier?.addresses ?? [];
      const selected = addresses.length === 1 ? addresses[0].id : currentId;
      select.disabled = !supplier;
      select.innerHTML =
        `<option value="">${supplier ? "请选择 API 地址" : "请先选择供应商"}</option>` +
        addresses
          .map(
            (a) =>
              `<option value="${a.id}" ${selected === a.id ? "selected" : ""}>${esc(a.label)} · ${esc(a.url)}</option>`,
          )
          .join("");
    }
    form.elements.supplierId.onchange = () => updateAddresses();
    updateAddresses(channel?.addressId);
    if (!channel) form.elements.namedItem("name").pattern = ".*\\S.*";
    form.onsubmit = (e) => {
      e.preventDefault();
      e.stopPropagation();
      const values = new FormData(form);
      const supplierId = Number(values.get("supplierId"));
      const addressId = Number(values.get("addressId"));
      if (!addressFor({ supplierId, addressId })) return;
      if (channel) {
        Object.assign(channel, {
          supplierId,
          addressId,
          priority: Number(values.get("priority")),
          weight: Number(values.get("weight")),
          mapping: values.get("mapping"),
        });
      } else {
        channels.push({
          id: Math.max(...channels.map((c) => c.id)) + 1,
          supplierId,
          name: values.get("name").trim(),
          addressId,
          type: values.get("type"),
          models: 0,
          priority: 10,
          weight: 100,
          region: "—",
          lastTest: "",
          status: "active",
        });
      }
      if (
        !channel ||
        (state.filters["channels-supplier"] &&
          state.filters["channels-supplier"] !== String(supplierId))
      )
        delete state.filters["channels-supplier"];
      if (!channel) {
        delete state.filters["channels-query"];
        delete state.filters["channels-status"];
      }
      form.reset();
      form.closest("dialog").close();
      render();
      toast("渠道已保存");
    };
  }
  function row(m) {
    const selected = Number(state.filters["md-supplier"]);
    const first =
      m.routes.find((r) => r.channel.supplierId === selected) ??
      m.routes.find((r) => r.enabled && r.channel.supplierId) ??
      m.routes.find((r) => r.enabled) ??
      m.routes[0];
    const ordered = [first, ...m.routes.filter((r) => r !== first)];
    const names = [...new Set(ordered.map((r) => supplierName(r.channel)))];
    const status = m.available ? "正常" : "无可用渠道";
    const tone = m.available ? "good" : "warning";
    return `<tr>
      <td><button class="md-plain md-name" data-action="directory-detail" data-id="${esc(m.id)}">${identity(m)}</button></td>
      <td>${brand(m) === unknown ? `<button class="table-link" data-action="directory-edit" data-id="${esc(m.id)}">${m.source === "渠道映射冲突" ? "映射冲突" : "未识别"}</button>` : `<span>${brand(m).name}</span>${m.override ? '<small class="md-manual">人工指定</small>' : ""}`}</td><td>${region(m)}</td><td><button class="md-plain md-supply" data-action="directory-channels" data-id="${esc(m.id)}"><span>${esc(names.join("、"))}</span></button></td>
      <td><button class="md-plain md-channels" data-action="directory-channels" data-id="${esc(m.id)}">
        <span class="md-route-name"><span>${esc(ordered.map((r) => r.channel.name).join("、"))}</span>${icon("chevron-right", "icon icon-sm")}</span>
        <span class="md-availability"><span class="md-bars" aria-hidden="true">${m.routes.map((r) => `<i class="${r.enabled ? "on" : ""}"></i>`).join("")}</span>${m.available} / ${m.routes.length} <span>可用</span></span>
      </button></td>
      <td><span class="status status-${m.hidden ? "neutral" : tone}">${m.hidden ? "已隐藏" : status}</span></td>
      <td><button class="md-plain md-result ${visible(m) ? "md-visible" : ""}" data-action="directory-detail" data-id="${esc(m.id)}">${icon(visible(m) ? "eye" : "eye-off", "icon icon-sm")}<span>${reason(m)}</span></button></td>
      <td><button class="table-link" data-action="directory-edit" data-id="${esc(m.id)}">编辑资料</button></td>
    </tr>`;
  }
  function view() {
    if (supplierTab()) return supplierView();
    const f = state.filters;
    const matches = (key, value) => !f[key] || f[key] === "all" || f[key] === value;
    const filtered = models.filter(
      (m) =>
        matchesText(
          [
            m.name,
            m.id,
            brand(m).name,
            brand(m).key,
            m.tags,
            m.type,
            m.base,
            ...m.routes.flatMap((r) => [r.channel.name, supplierName(r.channel), r.upstream]),
          ],
          "md-query",
        ) &&
        matches("md-brand", brand(m).name) &&
        (!f["md-supplier"] ||
          f["md-supplier"] === "all" ||
          suppliedBy(m, Number(f["md-supplier"]))) &&
        matches("md-region", region(m)) &&
        (byDisplay[f["md-display"]]?.(m) ?? true) &&
        (byRoute[f["md-route"]]?.(m) ?? true),
    );
    const pages = Math.max(1, Math.ceil(filtered.length / size));
    page = Math.min(page, pages);
    const active = filterKeys.some((k) => f[k] && (k === "md-query" || f[k] !== "all"));
    const stats = [
      ["全部模型", "box", models.length, ""],
      ["访客可见", "eye", count((m) => visible(m)), "md-display"],
      ["目录隐藏", "eye-off", count((m) => m.hidden), "md-display"],
      ["无可用渠道", "alert", count((m) => !m.available), "md-route"],
      ["厂商待确认", "server", count((m) => brand(m) === unknown), "md-brand", "未识别"],
    ];
    const summary = stats
      .map(
        ([title, glyph, total, key, value = title]) =>
          `<button class="md-plain" data-action="directory-summary" data-id="${key}" data-value="${value}" aria-pressed="${key ? f[key] === value : !active}"><span class="md-glyph">${icon(glyph)}</span><span>${title}</span><b>${total}</b></button>`,
      )
      .join("");
    const filters = `<div class="md-filters filter-bar">
      ${filterText("md-query", "搜索模型、ID、供应商或渠道", "搜索模型")}
      ${selectFilter("md-brand", "模型厂商", [
        ...options(
          "全部厂商",
          brands.map((b) => b.name),
        ),
        { value: unknown.name, label: "厂商待确认" },
      ])}
      ${selectFilter("md-supplier", "供应商", [{ value: "all", label: "全部供应商" }, ...supplierOptions()])}
      ${selectFilter("md-region", "厂商地区", options("全部地区", ["国内", "海外", "未分类"]))}
      ${selectFilter("md-display", "展示状态", options("展示状态", Object.keys(byDisplay)))}
      ${selectFilter("md-route", "渠道状态", options("渠道状态", Object.keys(byRoute)))}
      <button class="btn btn-ghost" data-action="directory-summary" ${active ? "" : "disabled"}>${icon("refresh", "icon icon-sm")}<span>重置</span></button>
    </div>`;
    const results = table(
      ["模型名称 / ID", "模型厂商", "地区", "供应商", "供应渠道", "目录状态", "访客展示", "操作"],
      filtered.slice((page - 1) * size, page * size).map(row),
      { label: "模型目录" },
    );
    const footer = `<div class="pagination"><span aria-live="polite"><span>匹配模型</span> <strong>${filtered.length}</strong></span><div class="pagination-actions">
      <button class="btn btn-sm" data-action="directory-prev" ${page === 1 ? "disabled" : ""}>上一页</button>
      <span>${page} / ${pages}</span>
      <button class="btn btn-sm" data-action="directory-next" ${page === pages ? "disabled" : ""}>下一页</button></div></div>`;
    const actions =
      button("预览模型目录", "preview", { icon: "eye" }) +
      button("推荐排序", "sort", { icon: "sort" }) +
      button("展示设置", "settings", { icon: "settings", primary: true });
    return `<div class="md-page">${header(actions)}
      <div class="md-stats" role="group" aria-label="按模型状态筛选">${summary}</div>
      ${panel("", filters + results, { flush: true, footer, className: "md-list" })}</div>`;
  }
  function show(title, body, footer, eyebrow = "模型管理") {
    openDrawer(title, `<div class="md-body">${body}</div>`, { eyebrow, footer });
    drawer.querySelector(".drawer-body").scrollTop = 0;
    drawer.querySelector(".drawer-header button").focus({ preventScroll: true });
  }
  function explain(m) {
    if (m.hidden) return "已手动隐藏。恢复后，模型将重新跟随全局展示设置。";
    if (!m.available) return "没有可用渠道。请检查关联渠道的启用状态和模型映射。";
    if (visible(m)) return "该模型有可用渠道，且符合当前访客展示策略。";
    if (region(m) === "未分类") return "厂商地区未确定。请在模型资料中确认厂商。";
    return "仅向访客展示国内模型，当前厂商被归为海外。";
  }
  function providerSource(m) {
    return m.override ? "人工指定" : m.source;
  }
  function detail(m, routesOnly) {
    const routeList = m.routes
      .map(
        ({ channel, upstream, enabled }) => `
      <div class="md-route">
        <div class="md-inline"><strong>${esc(channel.name)}</strong>
          <span class="status status-${enabled ? "good" : "neutral"}">${enabled ? "可用" : "映射已停用"}</span>
          ${enabled && channel.status === "degraded" ? "<small>性能波动</small>" : ""}
        </div>
        <button class="table-link" data-action="directory-go-channels" data-id="${channel.id}">查看渠道</button>
        <div class="md-inline md-route-meta"><span>供应商</span><strong>${esc(supplierName(channel))}</strong></div>
        <div class="md-inline"><span>上游模型 ID</span><code>${esc(upstream)}</code></div>
      </div>`,
      )
      .join("");
    const info = detailList([
      ["基础模型", esc(m.base)],
      ["模型厂商", `<span>${brand(m).name}</span> · <span>${region(m)}</span>`],
      ["识别依据", providerSource(m)],
      ...(routesOnly
        ? []
        : [
            ["模型类型", m.type],
            ["访客展示", reason(m)],
            ["登录客户", listed(m) ? customerScope(policy) : reason(m)],
          ]),
    ]);
    const scope = `<section class="md-note"><h3>展示说明</h3><p>${explain(m)}</p>
        ${button("展示设置", "settings", { small: true })}</section>`;
    show(
      routesOnly ? "供应渠道" : "模型详情",
      `<div>${identity(m)}<p>调用时使用展示名称下方的对外模型 ID。</p></div>${info}
        <section><h3 class="md-line"><span>供应渠道</span><small>${m.available} / ${m.routes.length} <span>可用</span></small></h3>${routeList}
        <p>目录预览中不展示供应商、渠道名称和上游映射。</p></section>
        ${routesOnly ? "" : scope}`,
      button("编辑资料", "edit", { id: m.id, primary: true }),
    );
  }
  function customerScope(config) {
    return config.discounted ? "仅展示客户享有优惠的模型" : "展示客户有权查看的全部模型";
  }
  function edit(m) {
    show(
      "编辑模型资料",
      `<form id="md-edit" class="md-stack">
      <div>${identity(m)}<p>模型 ID 来自渠道配置，修改展示名称不会更改调用参数。</p></div>
      <label class="field"><span>展示名称</span><input class="input" name="name" required maxlength="70" value="${esc(m.name)}"></label>
      <section class="md-provider"><div id="md-brand-preview" class="md-inline" aria-live="polite"></div>
      <details ${m.override || m.auto === unknown ? "open" : ""}><summary>纠正厂商</summary>
      <p>${m.source === "渠道映射冲突" ? "各渠道映射到不同厂商，请核对渠道后再指定。" : "默认按上游模型或对外模型 ID 识别，渠道名称不参与判断。"}</p>
      <label class="field"><span class="sr-only">模型厂商</span><select name="override" class="select lighting-select" data-size="sm">
        <option value="">自动识别</option>${brands.map((b) => `<option value="${b.key}" ${m.override === b.key ? "selected" : ""}>${b.name}</option>`).join("")}
      </select></label></details></section>
      <label class="field"><span>模型介绍</span><textarea name="description" class="textarea" rows="3" maxlength="300">${esc(m.description)}</textarea></label>
      <label class="field"><span>标签</span><input class="input" name="tags" placeholder="用空格或逗号分隔" maxlength="100" value="${esc(m.tags)}"></label>
      <label class="field"><span>目录展示</span><select class="select lighting-select" data-size="sm" name="visibility"><option value="default">跟随全局设置</option><option value="hide" ${m.hidden ? "selected" : ""}>从目录隐藏</option></select></label>
      <div class="md-note"><strong id="md-edit-result" aria-live="polite"></strong><p>仅影响模型目录，不改变渠道、价格或 API 调用权限。</p></div>
    </form>`,
      close + button("保存修改", "save-edit", { primary: true }),
    );
    const form = drawer.querySelector("#md-edit");
    const draft = () => ({
      ...m,
      ...Object.fromEntries(new FormData(form)),
      hidden: form.elements.visibility.value === "hide",
    });
    function update() {
      const item = draft();
      form.elements.namedItem("name").setCustomValidity(item.name.trim() ? "" : "请输入展示名称");
      drawer.querySelector("#md-brand-preview").innerHTML =
        `${logo(brand(item))}<strong>${brand(item).name}</strong> · <span>${region(item)}</span> · <span>${providerSource(item)}</span>`;
      drawer.querySelector("#md-edit-result").innerHTML =
        `<span>访客展示</span> · <span>${reason(item)}</span>`;
    }
    form.oninput = update;
    update();
    form.onsubmit = (e) => {
      e.preventDefault();
      e.stopPropagation();
      const next = draft();
      next.name = next.name.trim();
      next.tags = next.tags
        .split(/[，,\s]+/)
        .filter(Boolean)
        .join(" ");
      Object.assign(m, next);
      if (
        state.filters["md-brand"] &&
        !models.some((item) => brand(item).name === state.filters["md-brand"])
      )
        delete state.filters["md-brand"];
      save("模型资料已更新");
    };
  }
  const radio = (name, value, text, checked) =>
    `<label class="md-radio"><input type="radio" name="${name}" value="${value}" ${checked ? "checked" : ""}><span>${text}</span></label>`;
  function settings() {
    const rows = brands
      .map(
        (b) => `<div class="md-line">
      <span class="md-inline">${logo(b)}<span>${b.name}</span><small>${count((m) => brand(m) === b)}</small></span>
      <select class="select lighting-select" data-size="sm" name="${b.key}" aria-label="${b.name}">
        <option value="">${b.region === "国内" ? "自动 · 国内" : "自动 · 海外"}</option>
        ${["国内", "海外", "未分类"].map((r) => `<option value="${r}" ${policy.regions[b.key] === r ? "selected" : ""}>${r}</option>`).join("")}
      </select></div>`,
      )
      .join("");
    show(
      "展示设置",
      `<form id="md-policy" class="md-stack">
      <fieldset><legend>未登录访客</legend>
        ${radio("guest", "domestic", "仅展示国内模型", policy.domestic)}
        ${radio("guest", "all", "展示全部符合条件的模型", !policy.domestic)}
      </fieldset>
      <fieldset><legend>已登录客户</legend>
        ${radio("customer", "discount", "仅展示客户享有优惠的模型", policy.discounted)}
        ${radio("customer", "all", "展示客户有权查看的全部模型", !policy.discounted)}
        <p>实际展示范围还取决于客户的分组和授权。</p>
      </fieldset>
      <details><summary>厂商与地区</summary><p>调整地区会影响该厂商的所有模型。选择自动可恢复默认分类。</p>${rows}</details>
      <section class="md-note" id="md-impact" aria-live="polite"></section>
    </form>`,
      close + button("保存设置", "save-policy", { primary: true }),
    );
    const form = drawer.querySelector("#md-policy");
    function draft() {
      const { guest, customer, ...regions } = Object.fromEntries(new FormData(form));
      return { domestic: guest === "domestic", discounted: customer === "discount", regions };
    }
    function update() {
      const next = draft();
      const added = models.filter((m) => !visible(m) && visible(m, next));
      const removed = models.filter((m) => visible(m) && !visible(m, next));
      const before = count((m) => visible(m));
      const after = count((m) => visible(m, next));
      drawer.querySelector("#md-impact").innerHTML =
        `<h3><span>访客可见</span>　${before === after ? before : before + " → " + after}</h3>
        ${added.length ? `<p><b>新增展示</b>　${added.map((m) => esc(m.name)).join("、")}</p>` : ""}
        ${removed.length ? `<p><b>不再展示</b>　${removed.map((m) => esc(m.name)).join("、")}</p>` : ""}
        ${next.discounted !== policy.discounted ? `<p>${customerScope(next)}</p>` : ""}
        <p>手动隐藏或没有可用渠道的模型不会展示。</p>`;
    }
    form.onchange = update;
    update();
    form.onsubmit = (e) => {
      e.preventDefault();
      e.stopPropagation();
      policy = draft();
      save("展示设置已保存");
    };
  }
  function preview(mode = "guest") {
    const guest = mode === "guest";
    const order = sort === "manual" ? manualOrder : models.toSorted((a, b) => b[sort] - a[sort]);
    const rows = order.filter((m) => (guest ? visible(m) : listed(m)));
    const cards = rows
      .map(
        (m) => `<article>${identity(m)}<p>${esc(m.description)}</p>
      <div class="md-inline"><span>${brand(m).name}</span> · <span>${m.type}</span>
        ${m.tags
          .split(" ")
          .filter(Boolean)
          .map((t) => `<span class="badge">${esc(t)}</span>`)
          .join("")}</div></article>`,
      )
      .join("");
    show(
      "预览模型目录",
      `<div class="md-line"><div class="segments">
      <button data-action="directory-preview" aria-pressed="${guest}">未登录访客</button>
      <button data-action="directory-preview" data-value="admin" aria-pressed="${!guest}">当前管理员</button></div>
      <strong><span>可见模型</span>　${rows.length} / ${models.length}</strong></div>
      <p>${guest && policy.domestic ? "仅展示国内模型" : "展示全部符合条件的模型"}</p>
      <section class="md-preview">${cards || "<p>当前没有可展示的模型。</p>"}</section>`,
      button("查看未展示原因", "excluded", { value: mode }) +
        button("展示设置", "settings", { primary: true }),
    );
  }
  function excluded(mode) {
    const guest = mode !== "admin";
    const rows = models.filter((m) => (guest ? !visible(m) : !listed(m)));
    show(
      "未展示原因",
      rows
        .map(
          (m) =>
            `<div class="md-line">${identity(m)}${button(reason(m), "detail", { id: m.id, small: true })}</div>`,
        )
        .join("") || "<p>全部模型均已展示。</p>",
      button("返回预览", "preview", { value: mode }),
    );
  }
  function sorting() {
    const draft = manualOrder.filter(listed);
    show(
      "推荐排序",
      `<label class="field"><span>排序方式</span><select class="select lighting-select" data-size="sm" id="md-method">
      <option value="manual">手动排序</option><option value="requests">近 7 天请求量</option><option value="tokens">近 7 天 Token 用量</option>
      </select></label><p>预览仅包含已上架的模型。访客和客户将按各自的展示范围看到推荐结果。</p><div id="md-ranks"></div>`,
      close + button("保存排序", "save-order", { primary: true }),
    );
    const method = drawer.querySelector("#md-method");
    const ranks = drawer.querySelector("#md-ranks");
    method.value = sort;
    function update() {
      const key = method.value;
      const ranked = key === "manual" ? draft : draft.toSorted((a, b) => b[key] - a[key]);
      ranks.innerHTML = ranked
        .map(
          (m, i) => `<div class="md-line"><span class="md-rank">${i + 1}</span>${identity(m)}
        <span class="md-move">${key === "manual" ? [-1, 1].map((step) => `<button type="button" class="btn btn-sm" data-from="${i}" data-step="${step}" aria-label="${step < 0 ? "上移" : "下移"}" ${ranked[i + step] ? "" : "disabled"}>${icon(step < 0 ? "arrow-up" : "arrow-down")}</button>`).join("") : m[key].toLocaleString("zh-CN")}</span></div>`,
        )
        .join("");
    }
    method.onchange = update;
    update();
    ranks.onclick = (event) => {
      const target = event.target.closest("[data-step]");
      if (!target) return;
      const i = Number(target.dataset.from),
        j = i + Number(target.dataset.step);
      [draft[i], draft[j]] = [draft[j], draft[i]];
      update();
      const moves = ranks.querySelectorAll(`[data-from="${j}"]`);
      const next =
        [...moves].find((b) => !b.disabled && b.dataset.step === target.dataset.step) ||
        [...moves].find((b) => !b.disabled);
      next?.focus();
    };
    drawer.querySelector('[data-action="directory-save-order"]').onclick = () => {
      sort = method.value;
      if (sort === "manual") manualOrder = [...draft, ...manualOrder.filter((m) => !listed(m))];
      save("推荐排序已保存");
    };
  }
  function save(message) {
    closeDrawer();
    const trigger = document.activeElement;
    if (state.route === "models") {
      const root = document.querySelector(".md-page");
      root.outerHTML = view();
      const candidates = document.querySelectorAll(".md-page [data-action]");
      const next = [...candidates].find(
        (item) =>
          item.dataset.action === trigger?.dataset.action &&
          item.dataset.id === trigger?.dataset.id,
      );
      (next || document.querySelector(".md-filters input")).focus({ preventScroll: true });
    }
    toast(message);
  }
  function act(action, el) {
    const { id, value } = el.dataset;
    const model = models.find((m) => m.id === id);
    switch (action) {
      case "tab":
        location.hash = value === "suppliers" ? "#/models?tab=suppliers" : "#/models";
        break;
      case "supplier-edit":
      case "supplier-remove":
        document.getElementById("modal").close();
        supplierForm(
          suppliers.find((s) => s.id === Number(id)),
          action === "supplier-remove",
          value,
        );
        break;
      case "channel-models":
        relatedItems(
          channels.find((c) => c.id === Number(id)),
          action,
        );
        break;
      case "supplier-addresses":
      case "supplier-channels":
      case "supplier-models":
        relatedItems(
          suppliers.find((s) => s.id === Number(id)),
          action.slice(9),
        );
        break;
      case "unassigned":
        delete state.filters["channels-query"];
        delete state.filters["channels-status"];
        state.filters["channels-supplier"] = "0";
        navigate("channels");
        break;
      case "linked-channel":
      case "linked-model": {
        document.getElementById("modal").close();
        const isChannel = action === "linked-channel";
        if (isChannel) {
          state.filters["channels-query"] = channels.find((c) => c.id === Number(id)).name;
          delete state.filters["channels-status"];
          delete state.filters["channels-supplier"];
        } else {
          for (const key of filterKeys) delete state.filters[key];
          state.filters["md-query"] = id;
          page = 1;
        }
        window.addEventListener(
          "hashchange",
          () => (isChannel ? channelDetail(id) : detail(model, false)),
          { once: true },
        );
        location.hash = isChannel ? "#/channels" : "#/models";
        break;
      }
      case "summary":
        for (const key of filterKeys) delete state.filters[key];
        if (id) state.filters[id] = value;
        page = 1;
        render();
        break;
      case "prev":
        page = Math.max(1, page - 1);
        render();
        break;
      case "next":
        page++;
        render();
        break;
      case "detail":
      case "channels":
        detail(model, action === "channels");
        break;
      case "go-channels":
        state.filters["channels-query"] = channels.find((c) => c.id === Number(id)).name;
        delete state.filters["channels-status"];
        delete state.filters["channels-supplier"];
        closeDrawer();
        navigate("channels");
        break;
      case "edit":
        edit(model);
        break;
      case "settings":
        settings();
        break;
      case "save-edit":
        drawer.querySelector("#md-edit").requestSubmit();
        break;
      case "save-policy":
        drawer.querySelector("#md-policy").requestSubmit();
        break;
      case "preview":
        preview(value);
        break;
      case "excluded":
        excluded(value);
        break;
      case "sort":
        sorting();
        break;
    }
  }
  function filter(input) {
    // Keep focus and IME composition in the original control while updating results.
    state.filters[input.dataset.filter] = input.value;
    if (supplierTab()) {
      document.querySelector(".md-suppliers .table-scroll").outerHTML = supplierTable();
      return;
    }
    page = 1;
    const buffer = document.createElement("template");
    buffer.innerHTML = view();
    for (const selector of [".md-stats", ".md-list .table-scroll", ".md-list .panel-footer"]) {
      document.querySelector(selector).replaceWith(buffer.content.querySelector(selector));
    }
    document.querySelector(".md-filters button").disabled =
      buffer.content.querySelector(".md-filters button").disabled;
  }
  return { view, act, filter, channels, supplierName, addressFor, channelsView, channelForm };
};

// Prototype-only labels, consumed by the console's existing language switcher.
window.LightingModelCopy = {
  模型管理: "Model management",
  关闭: "Close",
  渠道: "Channel",
  全部状态: "All statuses",
  启用: "Active",
  渠道详情: "Channel details",
  "渠道 ID": "Channel ID",
  服务区域: "Region",
  已配置模型: "Configured models",
  最近测试: "Last test",
  调度与映射: "Routing and mappings",
  测试渠道: "Test channel",
  编辑配置: "Edit settings",
  中国: "China",
  中国华东: "East China",
  美国: "United States",
  美国西部: "US West",
  亚太: "Asia Pacific",
  "支持模型获取与映射、多密钥、优先级、权重、渠道测试和请求插件。上游凭据仅以掩码展示。":
    "This channel supports model mapping, multiple keys, priorities, weights, tests and request plugins. Credentials are masked.",

  关联模型: "Models",
  "API 地址": "API address",
  简称: "Short name",
  管理后台: "Admin console",
  接口名称: "Endpoint name",
  "接口 URL": "Endpoint URL",
  "如：通用接口": "e.g. General",
  通用接口: "General",
  视频接口: "Video",
  备用接口: "Backup",
  官方接口: "Official",
  兼容接口: "Compatible",
  方舟接口: "Ark",
  移除地址: "Remove address",
  添加地址: "Add address",
  请输入接口名称: "Enter an endpoint name",
  "请输入有效的 API 地址": "Enter a valid API address",
  "请填写不含凭据、查询参数或片段的 HTTP 或 HTTPS 地址":
    "Enter an HTTP or HTTPS URL without credentials, queries or fragments.",
  该供应商已添加此地址: "This supplier already has this address.",
  "确认更新以上渠道的 API 地址": "Apply this change to the channels above",
  以下渠道将使用新地址: "Channels switching to the new address",
  请先为以下渠道更换地址: "Select another address for these channels first",
  "请至少保留一个 API 地址": "Keep at least one API address",
  "搜索渠道、供应商或 API 地址": "Search channels, suppliers or URLs",
  搜索渠道: "Search channels",
  测试全部: "Test all",
  测试: "Test",
  请选择供应商: "Select a supplier",
  请先选择供应商: "Select a supplier first",
  "请选择 API 地址": "Select an API address",
  "供应商 / API 地址": "Supplier / API address",
  "协议 / 区域": "Protocol / region",
  "优先级 / 权重": "Priority / weight",
  "成功率 / 延迟": "Success / latency",
  "2 个渠道需要关注": "2 channels need attention",
  "Azure 日本东部延迟升高，Google AI 亚太出现限流。":
    "High latency in Azure Japan East and rate limiting in Google AI Asia Pacific.",
  "选择供应商提供的 API 地址，管理渠道密钥、模型映射和调度策略。":
    "Use a supplier address and configure credentials, mappings and routing.",
  "API 地址由供应商统一维护，渠道只选择已有地址。":
    "Choose from the API addresses managed by the supplier.",
  "京东云 · 主账户": "JD Cloud · Primary",
  "京东云 · 备用账户": "JD Cloud · Backup",
  "OpenAI 兼容": "OpenAI compatible",
  请求处理配置: "Request rules",

  模型与供应商: "Models & suppliers",
  "在这里统一维护 API 地址，渠道按供应商选择地址。":
    "Manage API addresses here. Each channel uses an address from its supplier.",
  全部供应商: "All suppliers",
  未指定: "Unassigned",
  未关联: "No channels",
  未指定供应商的渠道: "Unassigned channels",
  搜索供应商: "Search suppliers",
  "搜索供应商、地址、渠道或模型": "Search suppliers, URLs, channels or models",
  供应商列表: "Suppliers",
  覆盖模型: "Models",
  个模型: "models",
  备注: "Notes",
  选填: "Optional",
  新增供应商: "Add supplier",
  编辑供应商: "Edit supplier",
  删除供应商: "Delete supplier",
  确认删除供应商: "Delete supplier",
  供应商名称: "Supplier name",
  输入供应商名称: "Enter supplier name",
  请输入供应商名称: "Enter a supplier name",
  供应商名称已存在: "Supplier name already exists",
  供应商已删除: "Supplier deleted",
  供应商已保存: "Supplier saved",
  渠道已保存: "Channel saved",
  编辑渠道配置: "Edit channel",
  渠道名称: "Channel name",
  协议类型: "Protocol",
  优先级: "Priority",
  权重: "Weight",
  模型映射: "Model mapping",
  "对外模型 ID → 上游模型 ID": "Public ID → Upstream ID",
  新增渠道: "Add channel",
  渠道凭据: "Channel credential",
  "仅作演示，请勿填写真实密钥": "Demo only. Do not enter a real key.",
  "此操作仅修改原型中的模拟数据。": "Changes affect sample data for this session only.",
  "管理供应商连接、模型映射、调度权重与请求处理规则。":
    "Manage supplier connections, model mappings, routing weights and request rules.",
  渠道列表: "Channels",
  "搜索渠道、供应商或类型": "Search channels, suppliers or types",
  确认删除: "Confirm deletion",
  保存: "Save",
  视频生成: "Video generation",
  日本东部: "Japan East",
  "按对外模型 ID 汇总渠道，模型厂商和地区自动识别。":
    "Channels are grouped by public model ID. Developer, logo and region are detected automatically.",
  "模型目录、展示设置与供应商": "Catalog, visibility and suppliers",
  预览模型目录: "Preview catalog",
  推荐排序: "Ranking",
  展示设置: "Visibility",
  按模型状态筛选: "Filter by status",
  访客可见: "Guest visible",
  目录隐藏: "Hidden",
  无可用渠道: "No channels",
  访客不可见: "Guest hidden",
  地区限制: "Region filter",
  地区未确定: "No region",
  全部可用: "All available",
  部分可用: "Partial",
  "搜索模型、ID、供应商或渠道": "Model, ID, supplier or channel",
  视频: "Video",
  图像: "Image",
  向量: "Embedding",
  视觉: "Vision",
  文生视频: "Text to video",
  图生视频: "Image to video",
  文生图: "Text to image",
  语义检索: "Semantic search",
  企业问答: "Enterprise Q&A",
  "适用于复杂推理、代码生成和工具调用。": "Complex reasoning, code generation and tool use.",
  "支持图文分析、编程和复杂推理。": "Image and text analysis, coding and reasoning.",
  "适合代码审查和长文档分析。": "Code review and long document analysis.",
  "支持多模态问答和中文文档处理。": "Multimodal Q&A and Chinese documents.",
  "支持图文理解和推理。": "Image and text understanding and reasoning.",
  "根据文字或参考图生成视频。": "Generate video from text or a reference image.",
  "支持长文本阅读与代码分析。": "Long text and code analysis.",
  "适合中文推理和编程。": "Chinese reasoning and coding.",
  "适合低延迟文本任务。": "Low-latency text tasks.",
  "企业知识库问答模型。": "Answer questions from a company knowledge base.",
  "根据提示词生成图像。": "Generate images from a prompt.",
  "适合交互式对话。": "Interactive chat.",
  "支持图文分析和代码生成。": "Analyze images and text and generate code.",
  "适合多步骤推理和编程。": "Multi-step reasoning and coding.",
  "支持图像理解与编程。": "Image understanding and coding.",
  "适合实时对话。": "Real-time chat.",
  "适合复杂文本分析。": "Complex text analysis.",
  "支持图文推理。": "Image and text reasoning.",
  "适合海报与插画创作。": "Posters and illustrations.",
  "将文本转换为向量。": "Convert text to embeddings.",
  "OpenAI · 美西主通道": "OpenAI · US West",
  "Azure · 日本东部": "Azure · Japan East",
  "Anthropic · 企业账户": "Anthropic · Enterprise",
  "Google AI · 亚太": "Google AI · Asia Pacific",
  "DeepSeek · 官方": "DeepSeek · Direct",
  "阿里云百炼 · 主账户": "Bailian · Primary",
  "企业推理 · 备用": "Enterprise · Backup",
  "火山引擎 · 主账户": "Volcengine · Primary",
  搜索模型: "Search models",
  全部厂商: "Developers",
  全部地区: "Regions",
  模型厂商: "Developer",
  厂商地区: "Developer region",
  展示状态: "Visibility",
  渠道状态: "Channels",
  重置: "Reset",
  "模型名称 / ID": "Model name / ID",
  厂商: "Developer",
  地区: "Region",
  类型: "Type",
  可用渠道: "Channels",
  目录状态: "Catalog",
  访客展示: "Guests",
  操作: "Actions",
  模型目录: "Model catalog",
  匹配模型: "Matches",
  上一页: "Previous",
  下一页: "Next",
  未识别: "Unknown",
  国内: "Domestic",
  海外: "Overseas",
  未分类: "Unclassified",
  字节跳动: "ByteDance",
  阿里巴巴: "Alibaba",
  智谱: "Zhipu",
  月之暗面: "Moonshot",
  正常: "Listed",
  已隐藏: "Hidden",
  可见: "Visible",
  编辑资料: "Edit",
  展示说明: "Visibility details",
  "已手动隐藏。恢复后，模型将重新跟随全局展示设置。":
    "Hidden manually. Restore this listing to follow the global rules.",
  "没有可用渠道。请检查关联渠道的启用状态和模型映射。":
    "No available channels. Check the channel status and model mapping.",
  "该模型有可用渠道，且符合当前访客展示策略。":
    "This model has an active channel and meets the guest visibility rules.",
  "厂商地区未确定。请在模型资料中确认厂商。":
    "Region unknown. Check the developer in model details.",
  "仅向访客展示国内模型，当前厂商被归为海外。":
    "Guests only see domestic models. This developer is classified as overseas.",
  "目录展示设置不会改变 API 调用权限。": "Catalog visibility does not change API access.",
  关联渠道: "Linked channels",
  模型类型: "Model type",
  登录客户: "Customers",
  可用: "Available",
  不可用: "Unavailable",
  查看渠道: "View channel",
  "京东云 · JD": "JD Cloud · JD",
  "企业对话入口。": "Enterprise chat.",
  供应渠道: "Channels",
  基础模型: "Base model",
  "上游模型 ID": "Upstream ID",
  识别依据: "Developer source",
  厂商待确认: "Needs review",
  人工指定: "Manual",
  "根据模型 ID 识别": "From model ID",
  根据上游映射识别: "From upstream mapping",
  未匹配到厂商: "No developer matched",
  渠道映射冲突: "Conflicting developers",
  映射冲突: "Conflict",
  各渠道不同: "Varies by channel",
  纠正厂商: "Override developer",
  映射已停用: "Mapping disabled",
  性能波动: "Degraded",
  "调用时使用展示名称下方的对外模型 ID。":
    "Use the public model ID below the display name for API calls.",
  "目录预览中不展示供应商、渠道名称和上游映射。":
    "Suppliers, channels and mappings are hidden in the catalog preview.",
  "各渠道映射到不同厂商，请核对渠道后再指定。":
    "Mappings point to different developers. Check the channels before choosing one.",
  "默认按上游模型或对外模型 ID 识别，渠道名称不参与判断。":
    "Detection uses the upstream or public model ID and ignores channel names.",
  编辑模型资料: "Edit model details",
  "模型 ID 来自渠道配置，修改展示名称不会更改调用参数。":
    "The model ID comes from channel settings. Editing the name does not affect API calls.",
  展示名称: "Display name",
  自动识别: "Automatic",
  模型介绍: "Description",
  标签: "Tags",
  用空格或逗号分隔: "Separate with spaces or commas",
  目录展示: "Listing",
  跟随全局设置: "Follow global settings",
  从目录隐藏: "Hide from catalog",
  "仅影响模型目录，不改变渠道、价格或 API 调用权限。":
    "Only affects the catalog. Channels, prices and API access are unchanged.",
  保存修改: "Save changes",
  取消: "Cancel",
  模型资料已更新: "Model updated",
  未登录访客: "Guests",
  当前管理员: "Admin",
  仅展示国内模型: "Show domestic models only",
  展示全部符合条件的模型: "Show all eligible models",
  已登录客户: "Signed-in customers",
  仅展示客户享有优惠的模型: "Only models discounted for this customer",
  展示客户有权查看的全部模型: "All models the customer can access",
  "实际展示范围还取决于客户的分组和授权。":
    "Visibility also depends on the customer's groups and permissions.",
  厂商与地区: "Developers and regions",
  "调整地区会影响该厂商的所有模型。选择自动可恢复默认分类。":
    "Changes affect all models from the developer. Select Auto to restore defaults.",
  "自动 · 国内": "Auto · Domestic",
  "自动 · 海外": "Auto · Overseas",
  保存设置: "Save settings",
  新增展示: "Newly visible",
  不再展示: "No longer visible",
  "手动隐藏或没有可用渠道的模型不会展示。":
    "Hidden models and models without available channels stay out of the catalog.",
  展示设置已保存: "Visibility saved",
  可见模型: "Visible",
  "当前没有可展示的模型。": "No models to show.",
  查看未展示原因: "Why are models hidden?",
  未展示原因: "Hidden models",
  "全部模型均已展示。": "All models are visible.",
  返回预览: "Back to preview",
  排序方式: "Sort by",
  手动排序: "Manual",
  "近 7 天请求量": "Requests in the last 7 days",
  "近 7 天 Token 用量": "Tokens in the last 7 days",
  保存排序: "Save order",
  推荐排序已保存: "Ranking saved",
  上移: "Move up",
  下移: "Move down",
  "预览仅包含已上架的模型。访客和客户将按各自的展示范围看到推荐结果。":
    "Only listed models are included. Guests and customers see the ranked models visible to them.",
  关闭详情: "Close panel",
  没有匹配的记录: "No matches",
  "请调整筛选条件后重试。": "Adjust your filters and try again.",
};
