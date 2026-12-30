Page({data:{busy:false,result:"init"},request(){this.setData({busy:true});setTimeout(()=>this.setData({busy:false,result:"ready"}),900)}})
